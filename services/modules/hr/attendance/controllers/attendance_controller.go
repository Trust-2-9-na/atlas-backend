package controllers

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	attendancemodels "atlas-erp/services/modules/hr/attendance/models"
	employeemodels "atlas-erp/services/modules/hr/employee_biodata/models"
	"atlas-erp/services/modules/hr/hraccess"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Up to three in/out pairs per employee per calendar day (see applyClock).
const maxDailyAttendanceSegments = 3

var (
	ErrAttendanceAlreadyClockedIn         = errors.New("you already have an active clock-in — clock out before clocking in again")
	ErrAttendanceDailySessionLimitReached = errors.New("maximum number of work sessions for today reached — contact HR if you need assistance")
	ErrAttendanceNothingToClockOut        = errors.New("there is no open clock-in to clock out — clock in first")
)

func (c Construct) actorMayClockAttendance(r *http.Request, tenantID uuid.UUID, employee employeemodels.Employee) bool {
	claims := middlewares.GetUserClaims(r)
	if claims != nil && middlewares.TenantHRStaffFromClaims(claims) {
		return true
	}
	userUUID, err := uuid.Parse(middlewares.GetUserUUID(r))
	if err != nil {
		return false
	}
	if employee.UserID == nil || *employee.UserID != userUUID {
		return false
	}
	return true
}

type clockRequest struct {
	CardUID   string   `json:"card_uid"`
	QRData    string   `json:"qr_data"`
	ClockType string   `json:"clock_type"`
	ScannedAt string   `json:"scanned_at"`
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
	SelfieURL           string   `json:"selfie_url"`
	ProfileFaceVerified bool     `json:"profile_face_verified"`
	FaceMatchDistance   float64  `json:"face_match_distance,omitempty"`
	OfflineID string   `json:"offline_id"`
	DeviceID  string   `json:"device_id"`
	Notes     string   `json:"notes"`
}

type correctionRequest struct {
	EmployeeID   uuid.UUID                         `json:"employee_id"`
	Date         string                            `json:"date"`
	ClockInTime  string                            `json:"clock_in_time"`
	ClockOutTime string                            `json:"clock_out_time"`
	Status       attendancemodels.AttendanceStatus `json:"status"`
	Notes        string                            `json:"notes"`
}

type offlineSyncRequest struct {
	Records []clockRequest `json:"records"`
}

type qrPayload struct {
	CardUID string `json:"card_uid"`
}

func cardUIDFromClockRequest(req clockRequest) string {
	cardUID := strings.TrimSpace(req.CardUID)
	if cardUID != "" {
		return cardUID
	}
	if strings.TrimSpace(req.QRData) == "" {
		return ""
	}
	var payload qrPayload
	if err := json.Unmarshal([]byte(req.QRData), &payload); err != nil {
		return ""
	}
	return strings.TrimSpace(payload.CardUID)
}

func (c Construct) ClockAttendance(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	var req clockRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	cardUID := cardUIDFromClockRequest(req)
	if cardUID == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "card_uid or qr_data is required")
		return
	}
	scannedAt, ok := parseOptionalTime(w, req.ScannedAt, time.Now())
	if !ok {
		return
	}
	clockType := strings.ToLower(strings.TrimSpace(req.ClockType))
	if clockType == "" {
		clockType = "in"
	}
	if clockType != "in" && clockType != "out" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "clock_type must be in or out")
		return
	}

	card, employee, ok := c.cardAndEmployee(w, tenantID, cardUID)
	if !ok {
		return
	}
	if !c.actorMayClockAttendance(r, tenantID, employee) {
		corecontrollers.WriteError(w, http.StatusForbidden, "you may only clock attendance for your own employee profile")
		return
	}
	policy := c.defaultAttendancePolicy(tenantID)
	if ok := c.writeGeofenceEvaluation(w, tenantID, policy, req.Latitude, req.Longitude, employee); !ok {
		return
	}
	hasSelfie := strings.TrimSpace(req.SelfieURL) != ""
	profileOK := req.ProfileFaceVerified && !hasSelfie
	if policy.RequireSelfie && !hasSelfie && !profileOK {
		corecontrollers.WriteError(w, http.StatusBadRequest, "live identity check or selfie upload is required by the active attendance policy")
		return
	}

	attendance, err := c.applyClock(tenantID, employee.ID, card.CardUID, clockType, scannedAt, req)
	if err != nil {
		switch {
		case errors.Is(err, ErrAttendanceAlreadyClockedIn),
			errors.Is(err, ErrAttendanceDailySessionLimitReached),
			errors.Is(err, ErrAttendanceNothingToClockOut):
			corecontrollers.WriteError(w, http.StatusConflict, err.Error())
		default:
			corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to record attendance")
		}
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, attendance)
}

func (c Construct) ListAttendanceRecords(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	query := c.attendanceQuery(r, tenantID)
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		userUUID, err := uuid.Parse(middlewares.GetUserUUID(r))
		if err != nil {
			corecontrollers.WriteError(w, http.StatusForbidden, "access denied")
			return
		}
		empID, ok := hraccess.EmployeeUUIDForUser(c.DB, tenantID, userUUID)
		if !ok {
			corecontrollers.WriteError(w, http.StatusForbidden, "employee profile required")
			return
		}
		query = query.Where("employee_id = ?", empID)
	}
	var rows []attendancemodels.EmployeeAttendance
	if err := query.Order("attendance_date DESC, day_segment DESC, created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list attendance records")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) GetEmployeeAttendanceHistory(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	employeeID, err := uuid.Parse(strings.TrimSpace(r.URL.Query().Get("employee_id")))
	if tenantID == uuid.Nil || err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "employee_id is required")
		return
	}
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		userUUID, uerr := uuid.Parse(middlewares.GetUserUUID(r))
		if uerr != nil {
			corecontrollers.WriteError(w, http.StatusForbidden, "access denied")
			return
		}
		empID, ok := hraccess.EmployeeUUIDForUser(c.DB, tenantID, userUUID)
		if !ok || empID != employeeID {
			corecontrollers.WriteError(w, http.StatusForbidden, "access denied")
			return
		}
	}
	var rows []attendancemodels.EmployeeAttendance
	if err := c.attendanceQuery(r, tenantID).Where("employee_id = ?", employeeID).Order("attendance_date DESC, day_segment DESC, created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to load attendance history")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) SyncOfflineAttendance(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	var req offlineSyncRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	results := make([]map[string]any, 0, len(req.Records))
	policy := c.defaultAttendancePolicy(tenantID)
	for _, record := range req.Records {
		status := "synced"
		uid := cardUIDFromClockRequest(record)
		if strings.TrimSpace(record.OfflineID) == "" {
			status = "failed"
		} else {
			scannedAt, _ := parseOptionalTime(w, record.ScannedAt, time.Now())
			if uid == "" {
				status = "failed"
			} else {
				payload, _ := json.Marshal(record)
				pending := attendancemodels.PendingAttendanceSync{
					TenantID:   tenantID,
					OfflineID:  strings.TrimSpace(record.OfflineID),
					ScanMethod: "QR",
					CardUID:    uid,
					ClockType:  strings.ToLower(strings.TrimSpace(record.ClockType)),
					Payload:    payload,
					SyncStatus: "synced",
				}
				pending.ScannedAt = scannedAt
				pending.Latitude = record.Latitude
				pending.Longitude = record.Longitude
				if card, employee, ok := c.cardAndEmployee(nil, tenantID, uid); ok {
					pending.EmployeeID = card.EmployeeID
					switch {
					case !c.actorMayClockAttendance(r, tenantID, employee):
						status = "failed"
						pending.SyncStatus = "failed"
						pending.ErrorMessage = "cannot sync punches for cards that do not belong to your user"
					case policy.RequireSelfie && strings.TrimSpace(record.SelfieURL) == "" && !record.ProfileFaceVerified:
						status = "failed"
						pending.SyncStatus = "failed"
						pending.ErrorMessage = "policy requires selfie or profile-face-verified payloads"
					default:
						if okGeo, geoMsg := c.attendanceGeofenceOutcome(tenantID, policy, record.Latitude, record.Longitude, employee); !okGeo {
							status = "failed"
							pending.SyncStatus = "failed"
							pending.ErrorMessage = geoMsg
						} else if _, err := c.applyClock(tenantID, card.EmployeeID, card.CardUID, pending.ClockType, scannedAt, record); err != nil {
							status = "failed"
							pending.SyncStatus = "failed"
							pending.ErrorMessage = err.Error()
						}
					}
				} else {
					status = "failed"
					pending.SyncStatus = "failed"
					pending.ErrorMessage = "card not found"
				}
				_ = c.DB.Where("tenant_id = ? AND offline_id = ?", tenantID, pending.OfflineID).FirstOrCreate(&pending, pending).Error
			}
		}
		results = append(results, map[string]any{"offline_id": record.OfflineID, "status": status})
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (c Construct) CorrectAttendance(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	tenantID := middlewares.GetTenantID(r)
	approverID, _ := uuid.Parse(middlewares.GetUserUUID(r))
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	var req correctionRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	date, ok := parseDateOnly(w, req.Date)
	if !ok {
		return
	}
	clockIn, ok := optionalTimePtr(w, req.ClockInTime)
	if !ok {
		return
	}
	clockOut, ok := optionalTimePtr(w, req.ClockOutTime)
	if !ok {
		return
	}
	status := req.Status
	if status == "" {
		status = attendancemodels.AttendanceStatusPresent
	}
	attendance := attendancemodels.EmployeeAttendance{
		TenantID:       tenantID,
		EmployeeID:     req.EmployeeID,
		AttendanceDate: date,
		DaySegment:     1,
		ScanMethod:     "Manual",
		Status:         status,
		Notes:          strings.TrimSpace(req.Notes),
		ApprovedBy:     &approverID,
		ApprovedAt:     ptrTime(time.Now()),
		ClockInTime:    clockIn,
		ClockOutTime:   clockOut,
	}
	hours := hoursBetween(clockIn, clockOut)
	attendance.TotalHoursWorked = hours
	if err := c.DB.Where(
		"tenant_id = ? AND employee_id = ? AND attendance_date = ? AND day_segment = ?", tenantID, req.EmployeeID, date, 1,
	).Assign(attendance).FirstOrCreate(&attendance).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to correct attendance")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, attendance)
}

func (c Construct) AttendanceSummaryReport(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	summary := c.summaryReport(r, tenantID)
	corecontrollers.WriteJSON(w, http.StatusOK, summary)
}

func (c Construct) ExportAttendanceRecords(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	var rows []attendancemodels.EmployeeAttendance
	if err := c.attendanceQuery(r, tenantID).Order("attendance_date DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to export attendance records")
		return
	}
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	_ = writer.Write([]string{"date", "employee_id", "clock_in", "clock_out", "status", "late", "early_departure", "hours"})
	for _, row := range rows {
		_ = writer.Write([]string{
			row.AttendanceDate.Format("2006-01-02"),
			row.EmployeeID.String(),
			formatTimePtr(row.ClockInTime),
			formatTimePtr(row.ClockOutTime),
			string(row.Status),
			strconv.FormatBool(row.IsLate),
			strconv.FormatBool(row.IsEarlyDeparture),
			formatFloatPtr(row.TotalHoursWorked),
		})
	}
	writer.Flush()
	writeCSV(w, "attendance-records.csv", buf.Bytes())
}

func (c Construct) ExportAttendanceSummary(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	summary := c.summaryReport(r, tenantID)
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	_ = writer.Write([]string{"metric", "value"})
	for key, value := range summary {
		_ = writer.Write([]string{key, strconv.FormatInt(value, 10)})
	}
	writer.Flush()
	writeCSV(w, "attendance-summary.csv", buf.Bytes())
}

func (c Construct) attendanceQuery(r *http.Request, tenantID uuid.UUID) *gorm.DB {
	query := c.DB.Where("tenant_id = ?", tenantID)
	if start := strings.TrimSpace(r.URL.Query().Get("start_date")); start != "" {
		if parsed, err := time.Parse("2006-01-02", start); err == nil {
			query = query.Where("attendance_date >= ?", parsed)
		}
	}
	if end := strings.TrimSpace(r.URL.Query().Get("end_date")); end != "" {
		if parsed, err := time.Parse("2006-01-02", end); err == nil {
			query = query.Where("attendance_date <= ?", parsed)
		}
	}
	if employeeID := strings.TrimSpace(r.URL.Query().Get("employee_id")); employeeID != "" {
		if parsed, err := uuid.Parse(employeeID); err == nil {
			query = query.Where("employee_id = ?", parsed)
		}
	}
	if status := strings.TrimSpace(r.URL.Query().Get("status")); status != "" {
		query = query.Where("status = ?", status)
	}
	return query
}

func (c Construct) applyClock(tenantID, employeeID uuid.UUID, cardUID, clockType string, scannedAt time.Time, req clockRequest) (attendancemodels.EmployeeAttendance, error) {
	storedSelfie := strings.TrimSpace(req.SelfieURL)
	if storedSelfie == "" && req.ProfileFaceVerified {
		storedSelfie = attendanceProfileFaceVerifiedMarker
	}

	date := truncateDate(scannedAt)
	var segments []attendancemodels.EmployeeAttendance
	if err := c.DB.Where("tenant_id = ? AND employee_id = ? AND attendance_date = ?", tenantID, employeeID, date).
		Order("day_segment ASC").
		Find(&segments).Error; err != nil {
		return attendancemodels.EmployeeAttendance{}, err
	}

	var openIdx = -1
	for i := range segments {
		if segments[i].ClockInTime != nil && segments[i].ClockOutTime == nil {
			openIdx = i
			break
		}
	}

	if strings.EqualFold(strings.TrimSpace(clockType), "in") || clockType == "" {
		if openIdx >= 0 {
			return segments[openIdx], ErrAttendanceAlreadyClockedIn
		}
		if len(segments) >= maxDailyAttendanceSegments {
			return attendancemodels.EmployeeAttendance{}, ErrAttendanceDailySessionLimitReached
		}
		nextSeg := uint8(len(segments) + 1)
		att := attendancemodels.EmployeeAttendance{
			TenantID:       tenantID,
			EmployeeID:     employeeID,
			AttendanceDate: date,
			DaySegment:     nextSeg,
			ScanMethod:     "QR",
			CardUID:        cardUID,
			Status:         attendancemodels.AttendanceStatusPresent,
			IsSynced:       true,
			DeviceID:       strings.TrimSpace(req.DeviceID),
			UserAgent:      "",
			OfflineID:      strings.TrimSpace(req.OfflineID),
			Notes:          strings.TrimSpace(req.Notes),
			ClockInTime:    &scannedAt,
			ClockInLatitude: req.Latitude,
			ClockInLongitude: req.Longitude,
			SelfieURLIn: storedSelfie,
		}
		att.TotalHoursWorked = hoursBetween(att.ClockInTime, att.ClockOutTime)
		return att, c.DB.Create(&att).Error
	}

	if openIdx < 0 {
		return attendancemodels.EmployeeAttendance{}, ErrAttendanceNothingToClockOut
	}
	open := segments[openIdx]
	open.ClockOutTime = &scannedAt
	open.ClockOutLatitude = req.Latitude
	open.ClockOutLongitude = req.Longitude
	open.SelfieURLOut = storedSelfie
	open.TotalHoursWorked = hoursBetween(open.ClockInTime, open.ClockOutTime)
	return open, c.DB.Save(&open).Error
}

func (c Construct) cardAndEmployee(w http.ResponseWriter, tenantID uuid.UUID, cardUID string) (attendancemodels.EmployeeCard, employeemodels.Employee, bool) {
	var card attendancemodels.EmployeeCard
	if err := c.DB.Where("tenant_id = ? AND card_uid = ? AND is_active = ?", tenantID, cardUID, true).First(&card).Error; err != nil {
		if w != nil {
			corecontrollers.WriteError(w, http.StatusNotFound, "active employee card not found")
		}
		return card, employeemodels.Employee{}, false
	}
	var employee employeemodels.Employee
	if err := c.DB.Where("tenant_id = ? AND id = ? AND is_active = ?", tenantID, card.EmployeeID, true).First(&employee).Error; err != nil {
		if w != nil {
			corecontrollers.WriteError(w, http.StatusForbidden, "employee is not active")
		}
		return card, employee, false
	}
	return card, employee, true
}

func (c Construct) defaultAttendancePolicy(tenantID uuid.UUID) attendancemodels.AttendancePolicy {
	var policy attendancemodels.AttendancePolicy
	if err := c.DB.Where("tenant_id = ? AND is_active = ? AND is_default = ?", tenantID, true, true).First(&policy).Error; err == nil {
		return policy
	}
	return attendancemodels.AttendancePolicy{RequireGPS: true, DefaultGeofenceRadiusMeters: 200}
}

type attendanceFenceZone struct {
	lat       float64
	lon       float64
	radiusM   int
}

func (c Construct) attendanceFenceZones(tenantID uuid.UUID, policy attendancemodels.AttendancePolicy, employee employeemodels.Employee) []attendanceFenceZone {
	var zones []attendanceFenceZone
	var locations []attendancemodels.GeofenceLocation
	_ = c.DB.Where("tenant_id = ? AND is_active = ?", tenantID, true).Find(&locations).Error
	for _, loc := range locations {
		rm := loc.RadiusMeters
		if rm <= 0 {
			rm = policy.DefaultGeofenceRadiusMeters
			if rm <= 0 {
				rm = 250
			}
		}
		zones = append(zones, attendanceFenceZone{lat: loc.Latitude, lon: loc.Longitude, radiusM: rm})
	}
	branchUUID := employee.BranchID
	if branchUUID == nil && employee.DepartmentID != nil {
		var dep employeemodels.Department
		if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, *employee.DepartmentID).First(&dep).Error; err == nil && dep.BranchID != nil {
			branchUUID = dep.BranchID
		}
	}
	if branchUUID != nil {
		var br employeemodels.Branch
		if err := c.DB.Where("tenant_id = ? AND id = ? AND is_active = ?", tenantID, *branchUUID, true).First(&br).Error; err == nil {
			if br.Latitude != nil && br.Longitude != nil && br.GeofenceRadiusMeters > 0 {
				zones = append(zones, attendanceFenceZone{lat: *br.Latitude, lon: *br.Longitude, radiusM: br.GeofenceRadiusMeters})
			}
		}
	}
	return zones
}

func (c Construct) attendanceGeofenceOutcome(tenantID uuid.UUID, policy attendancemodels.AttendancePolicy, lat, lon *float64, employee employeemodels.Employee) (ok bool, userMessage string) {
	if policy.RequireGPS && (lat == nil || lon == nil) {
		return false, "gps coordinates are required"
	}
	if !policy.EnforceGeofencing || policy.AllowOutsideGeofence || lat == nil || lon == nil {
		return true, ""
	}
	zones := c.attendanceFenceZones(tenantID, policy, employee)
	if len(zones) == 0 {
		return false, "no active geofence zones — configure a branch office location (HR · Branches) or add zones under Attendance · Geofences"
	}
	for _, z := range zones {
		if distanceMeters(*lat, *lon, z.lat, z.lon) <= float64(z.radiusM) {
			return true, ""
		}
	}
	return false, "attendance scan is outside geofence (not inside tenant zones or your branch office perimeter)"
}

func (c Construct) writeGeofenceEvaluation(w http.ResponseWriter, tenantID uuid.UUID, policy attendancemodels.AttendancePolicy, lat, lon *float64, employee employeemodels.Employee) bool {
	okGeo, geoMsg := c.attendanceGeofenceOutcome(tenantID, policy, lat, lon, employee)
	if okGeo {
		return true
	}
	status := http.StatusForbidden
	if policy.RequireGPS && (lat == nil || lon == nil) {
		status = http.StatusBadRequest
	}
	corecontrollers.WriteError(w, status, geoMsg)
	return false
}

func (c Construct) summaryReport(r *http.Request, tenantID uuid.UUID) map[string]int64 {
	result := map[string]int64{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	count := func(key string, query *gorm.DB) {
		defer wg.Done()
		var value int64
		query.Count(&value)
		mu.Lock()
		result[key] = value
		mu.Unlock()
	}
	wg.Add(5)
	go count("employees", c.DB.Model(&employeemodels.Employee{}).Where("tenant_id = ? AND is_active = ?", tenantID, true))
	go count("records", c.attendanceQuery(r, tenantID).Model(&attendancemodels.EmployeeAttendance{}))
	go count("present", c.attendanceQuery(r, tenantID).Model(&attendancemodels.EmployeeAttendance{}).Where("status = ?", attendancemodels.AttendanceStatusPresent))
	go count("late", c.attendanceQuery(r, tenantID).Model(&attendancemodels.EmployeeAttendance{}).Where("is_late = ?", true))
	go count("early_departure", c.attendanceQuery(r, tenantID).Model(&attendancemodels.EmployeeAttendance{}).Where("is_early_departure = ?", true))
	wg.Wait()
	var distinctEmpDays int64
	dq := c.attendanceQuery(r, tenantID).Model(&attendancemodels.EmployeeAttendance{})
	if err := dq.Distinct("employee_id", "attendance_date").Count(&distinctEmpDays).Error; err != nil {
		distinctEmpDays = result["records"]
	}
	result["absent_estimate"] = result["employees"] - distinctEmpDays
	if result["absent_estimate"] < 0 {
		result["absent_estimate"] = 0
	}
	return result
}

func parseOptionalTime(w http.ResponseWriter, value string, fallback time.Time) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback, true
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "time must be RFC3339")
		return time.Time{}, false
	}
	return parsed, true
}

func optionalTimePtr(w http.ResponseWriter, value string) (*time.Time, bool) {
	if strings.TrimSpace(value) == "" {
		return nil, true
	}
	parsed, ok := parseOptionalTime(w, value, time.Now())
	if !ok {
		return nil, false
	}
	return &parsed, true
}

func parseDateOnly(w http.ResponseWriter, value string) (time.Time, bool) {
	parsed, err := time.Parse("2006-01-02", strings.TrimSpace(value))
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
		return time.Time{}, false
	}
	return parsed, true
}

func truncateDate(value time.Time) time.Time {
	y, m, d := value.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, value.Location())
}

func hoursBetween(start, end *time.Time) *float64 {
	if start == nil || end == nil || end.Before(*start) {
		return nil
	}
	hours := end.Sub(*start).Hours()
	return &hours
}

func ptrTime(value time.Time) *time.Time {
	return &value
}

func distanceMeters(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadius = 6371000
	toRad := func(deg float64) float64 { return deg * math.Pi / 180 }
	dLat := toRad(lat2 - lat1)
	dLon := toRad(lon2 - lon1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(toRad(lat1))*math.Cos(toRad(lat2))*math.Sin(dLon/2)*math.Sin(dLon/2)
	return earthRadius * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

func formatTimePtr(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.Format(time.RFC3339)
}

func formatFloatPtr(value *float64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatFloat(*value, 'f', 2, 64)
}

func writeCSV(w http.ResponseWriter, filename string, body []byte) {
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

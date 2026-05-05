package models

import (
	"time"

	"atlas-erp/libs/database"

	"github.com/google/uuid"
)

type AttendanceStatus string

const (
	AttendanceStatusPresent        AttendanceStatus = "Present"
	AttendanceStatusAbsent         AttendanceStatus = "Absent"
	AttendanceStatusLate           AttendanceStatus = "Late"
	AttendanceStatusEarlyDeparture AttendanceStatus = "Early_Departure"
	AttendanceStatusHalfDay        AttendanceStatus = "Half_Day"
	AttendanceStatusOnLeave        AttendanceStatus = "On_Leave"
)

type AttendancePolicy struct {
	database.Base
	TenantID                    uuid.UUID `gorm:"type:uuid;not null;index;uniqueIndex:idx_attendance_policies_tenant_name,priority:1" json:"tenant_id"`
	Name                        string    `gorm:"size:100;not null;uniqueIndex:idx_attendance_policies_tenant_name,priority:2" json:"name"`
	Description                 string    `json:"description"`
	WorkHoursPerDay             float64   `gorm:"type:decimal(4,2);default:8.00" json:"work_hours_per_day"`
	LateGracePeriodMinutes      int       `gorm:"default:15" json:"late_grace_period_minutes"`
	EarlyDepartureGraceMinutes  int       `gorm:"default:15" json:"early_departure_grace_minutes"`
	DefaultScanMethod           string    `gorm:"size:30;default:'QR'" json:"default_scan_method"`
	EnforceGeofencing           bool      `gorm:"default:false" json:"enforce_geofencing"`
	DefaultGeofenceRadiusMeters int       `gorm:"default:200" json:"default_geofence_radius_meters"`
	AllowOutsideGeofence        bool      `gorm:"default:false" json:"allow_outside_geofence"`
	RequireSelfie               bool      `gorm:"default:false" json:"require_selfie"`
	RequireGPS                  bool      `gorm:"default:true" json:"require_gps"`
	IsActive                    bool      `gorm:"default:true;index" json:"is_active"`
	IsDefault                   bool      `gorm:"default:false;index" json:"is_default"`
}

type GeofenceLocation struct {
	database.Base
	TenantID     uuid.UUID `gorm:"type:uuid;not null;index;uniqueIndex:idx_geofence_locations_tenant_name,priority:1" json:"tenant_id"`
	Name         string    `gorm:"size:150;not null;uniqueIndex:idx_geofence_locations_tenant_name,priority:2" json:"name"`
	Latitude     float64   `gorm:"type:decimal(10,8);not null" json:"latitude"`
	Longitude    float64   `gorm:"type:decimal(11,8);not null" json:"longitude"`
	RadiusMeters int       `gorm:"default:250" json:"radius_meters"`
	IsActive     bool      `gorm:"default:true;index" json:"is_active"`
	Notes        string    `json:"notes"`
}

type EmployeeCard struct {
	database.Base
	TenantID   uuid.UUID  `gorm:"type:uuid;not null;index:idx_employee_cards_employee,priority:1;uniqueIndex:idx_employee_cards_active_uid,where:is_active = true,priority:1" json:"tenant_id"`
	EmployeeID uuid.UUID  `gorm:"type:uuid;not null;index:idx_employee_cards_employee,priority:2" json:"employee_id"`
	CardType   string     `gorm:"size:30;not null;default:'QR'" json:"card_type"`
	CardUID    string     `gorm:"size:255;not null;uniqueIndex:idx_employee_cards_active_uid,where:is_active = true,priority:2" json:"card_uid"`
	QRData     string     `json:"qr_data"`
	IsActive   bool       `gorm:"default:true;index" json:"is_active"`
	IssuedDate *time.Time `json:"issued_date,omitempty"`
	ExpiryDate *time.Time `json:"expiry_date,omitempty"`
}

type EmployeeAttendance struct {
	database.Base
	// TenantID indexes: tenant+date scans, plus composite unique per calendar day segment (below).
	TenantID          uuid.UUID        `gorm:"type:uuid;not null;index:idx_attendance_tenant_date,priority:1;index:idx_attendance_method,priority:1;index:idx_attendance_offline,where:is_synced = false,priority:1;uniqueIndex:uniq_attendance_day_seg,priority:1" json:"tenant_id"`
	EmployeeID        uuid.UUID        `gorm:"type:uuid;not null;index:idx_attendance_employee_day,priority:1;uniqueIndex:uniq_attendance_day_seg,priority:2" json:"employee_id"`
	AttendanceDate    time.Time        `gorm:"type:date;not null;index:idx_attendance_tenant_date,priority:2;index:idx_attendance_employee_day,priority:2;uniqueIndex:uniq_attendance_day_seg,priority:3" json:"attendance_date"`
	DaySegment        uint8            `gorm:"type:smallint;not null;default:1;uniqueIndex:uniq_attendance_day_seg,priority:4" json:"day_segment"`
	ClockInTime       *time.Time       `json:"clock_in_time,omitempty"`
	ClockOutTime      *time.Time       `json:"clock_out_time,omitempty"`
	ScanMethod        string           `gorm:"size:30;not null;default:'QR';index:idx_attendance_method,priority:2" json:"scan_method"`
	CardUID           string           `gorm:"size:255" json:"card_uid"`
	ClockInLatitude   *float64         `gorm:"type:decimal(10,8)" json:"clock_in_latitude,omitempty"`
	ClockInLongitude  *float64         `gorm:"type:decimal(11,8)" json:"clock_in_longitude,omitempty"`
	ClockOutLatitude  *float64         `gorm:"type:decimal(10,8)" json:"clock_out_latitude,omitempty"`
	ClockOutLongitude *float64         `gorm:"type:decimal(11,8)" json:"clock_out_longitude,omitempty"`
	SelfieURLIn       string           `json:"selfie_url_in"`
	SelfieURLOut      string           `json:"selfie_url_out"`
	Status            AttendanceStatus `gorm:"type:varchar(30);default:'Present';index" json:"status"`
	IsLate            bool             `gorm:"default:false" json:"is_late"`
	IsEarlyDeparture  bool             `gorm:"default:false" json:"is_early_departure"`
	TotalHoursWorked  *float64         `gorm:"type:decimal(5,2)" json:"total_hours_worked,omitempty"`
	OfflineID         string           `gorm:"size:100;index" json:"offline_id"`
	DeviceID          string           `gorm:"size:100" json:"device_id"`
	UserAgent         string           `json:"user_agent"`
	IsSynced          bool             `gorm:"default:true;index:idx_attendance_offline,where:is_synced = false,priority:2" json:"is_synced"`
	Notes             string           `json:"notes"`
	ApprovedBy        *uuid.UUID       `gorm:"type:uuid;index" json:"approved_by,omitempty"`
	ApprovedAt        *time.Time       `json:"approved_at,omitempty"`
}

func (EmployeeAttendance) TableName() string {
	return "employee_attendance"
}

type PendingAttendanceSync struct {
	database.Base
	TenantID      uuid.UUID  `gorm:"type:uuid;not null;index:idx_pending_sync_status,priority:1;uniqueIndex:idx_pending_offline_id,priority:1" json:"tenant_id"`
	OfflineID     string     `gorm:"size:100;not null;uniqueIndex:idx_pending_offline_id,priority:2" json:"offline_id"`
	EmployeeID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"employee_id"`
	ScanMethod    string     `gorm:"size:30;default:'QR'" json:"scan_method"`
	CardUID       string     `gorm:"size:255" json:"card_uid"`
	ClockType     string     `gorm:"size:10;not null" json:"clock_type"`
	ScannedAt     time.Time  `gorm:"not null" json:"scanned_at"`
	Latitude      *float64   `gorm:"type:decimal(10,8)" json:"latitude,omitempty"`
	Longitude     *float64   `gorm:"type:decimal(11,8)" json:"longitude,omitempty"`
	Payload       []byte     `gorm:"type:jsonb;not null" json:"payload"`
	SyncStatus    string     `gorm:"size:20;default:'pending';index:idx_pending_sync_status,priority:2" json:"sync_status"`
	RetryCount    int        `gorm:"default:0" json:"retry_count"`
	ErrorMessage  string     `json:"error_message"`
	LastAttemptAt *time.Time `json:"last_attempt_at,omitempty"`
}

func (PendingAttendanceSync) TableName() string {
	return "pending_attendance_sync"
}

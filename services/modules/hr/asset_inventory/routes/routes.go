package routes

import (
	"net/http"

	"atlas-erp/services/modules/hr/asset_inventory/controllers"

	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

func RegisterRoutes(router *mux.Router, db *gorm.DB) {
	c := controllers.Construct{DB: db}

	router.HandleFunc("/asset-inventory", c.Status).Methods(http.MethodGet)

	router.HandleFunc("/asset-inventory/categories", c.ListAssetCategories).Methods(http.MethodGet)
	router.HandleFunc("/asset-inventory/categories", c.CreateAssetCategory).Methods(http.MethodPost)
	router.HandleFunc("/asset-inventory/categories/{id}", c.GetAssetCategory).Methods(http.MethodGet)
	router.HandleFunc("/asset-inventory/categories/{id}", c.UpdateAssetCategory).Methods(http.MethodPut, http.MethodPatch)
	router.HandleFunc("/asset-inventory/categories/{id}", c.DeleteAssetCategory).Methods(http.MethodDelete)

	router.HandleFunc("/asset-inventory/me/tracked-assets", c.ListMyTrackedAssets).Methods(http.MethodGet)
	router.HandleFunc("/asset-inventory/me/maintenance-requests", c.ListMyAssetMaintenanceRequests).Methods(http.MethodGet)

	router.HandleFunc("/asset-inventory/me/custody-return-requests", c.CreateMyCustodyReturnRequest).Methods(http.MethodPost)
	router.HandleFunc("/asset-inventory/me/custody-return-requests", c.ListMyCustodyReturnRequests).Methods(http.MethodGet)
	router.HandleFunc("/asset-inventory/me/custody-return-requests/{id}/cancel", c.CancelMyCustodyReturnRequest).Methods(http.MethodPost, http.MethodPatch)

	router.HandleFunc("/asset-inventory/custody-return-requests", c.ListCustodyReturnRequests).Methods(http.MethodGet)
	router.HandleFunc("/asset-inventory/custody-return-requests/{id}/approve", c.ApproveCustodyReturnRequest).Methods(http.MethodPost, http.MethodPatch)
	router.HandleFunc("/asset-inventory/custody-return-requests/{id}/reject", c.RejectCustodyReturnRequest).Methods(http.MethodPost, http.MethodPatch)

	router.HandleFunc("/asset-inventory/asset-photos/upload", c.UploadAssetPhoto).Methods(http.MethodPost)
	router.HandleFunc("/asset-inventory/asset-photos/{filename}", c.ServeAssetPhoto).Methods(http.MethodGet)
	router.HandleFunc("/asset-inventory/maintenance-evidence/{filename}", c.ServeMaintenanceEvidence).Methods(http.MethodGet)

	router.HandleFunc("/asset-inventory/assets", c.ListAssets).Methods(http.MethodGet)
	router.HandleFunc("/asset-inventory/assets", c.CreateAsset).Methods(http.MethodPost)
	router.HandleFunc("/asset-inventory/assets/{id}", c.GetAsset).Methods(http.MethodGet)
	router.HandleFunc("/asset-inventory/assets/{id}", c.UpdateAsset).Methods(http.MethodPut, http.MethodPatch)
	router.HandleFunc("/asset-inventory/assets/{id}", c.DeleteAsset).Methods(http.MethodDelete)

	router.HandleFunc("/asset-inventory/assignments", c.ListAssetAssignments).Methods(http.MethodGet)
	router.HandleFunc("/asset-inventory/assignments", c.AssignAsset).Methods(http.MethodPost)
	router.HandleFunc("/asset-inventory/assignments/{id}/transfer", c.TransferAssetAssignment).Methods(http.MethodPost, http.MethodPatch)
	router.HandleFunc("/asset-inventory/assignments/{id}/return", c.ReturnAsset).Methods(http.MethodPost, http.MethodPatch)

	router.HandleFunc("/asset-inventory/handovers", c.ListAssetHandovers).Methods(http.MethodGet)
	router.HandleFunc("/asset-inventory/handovers/{id}", c.GetAssetHandover).Methods(http.MethodGet)

	router.HandleFunc("/asset-inventory/history/note", c.CreateManualAssetHistoryNote).Methods(http.MethodPost)
	router.HandleFunc("/asset-inventory/history", c.ListAssetHistory).Methods(http.MethodGet)

	router.HandleFunc("/asset-inventory/maintenance", c.ListMaintenanceRequests).Methods(http.MethodGet)
	router.HandleFunc("/asset-inventory/maintenance", c.CreateMaintenanceRequest).Methods(http.MethodPost)
	router.HandleFunc("/asset-inventory/maintenance/{id}/resolve", c.ResolveMaintenanceRequest).Methods(http.MethodPost, http.MethodPatch)
	router.HandleFunc("/asset-inventory/maintenance/{id}/cancel", c.CancelMaintenanceRequest).Methods(http.MethodPost, http.MethodPatch)
	router.HandleFunc("/asset-inventory/maintenance/{id}", c.UpdateMaintenanceRequest).Methods(http.MethodPatch)

	router.HandleFunc("/asset-inventory/documents", c.ListAssetDocuments).Methods(http.MethodGet)
	router.HandleFunc("/asset-inventory/documents", c.CreateAssetDocument).Methods(http.MethodPost)
	router.HandleFunc("/asset-inventory/documents/{id}", c.GetAssetDocument).Methods(http.MethodGet)
	router.HandleFunc("/asset-inventory/documents/{id}", c.DeleteAssetDocument).Methods(http.MethodDelete)

	router.HandleFunc("/asset-inventory/reports/summary", c.AssetSummaryReport).Methods(http.MethodGet)
	router.HandleFunc("/asset-inventory/reports/summary/export", c.ExportAssetSummary).Methods(http.MethodGet)
	router.HandleFunc("/asset-inventory/reports/assets/export", c.ExportAssets).Methods(http.MethodGet)
	router.HandleFunc("/asset-inventory/reports/handovers/export", c.ExportAssetHandovers).Methods(http.MethodGet)
}

package models

import (
	"time"

	"gorm.io/gorm"
)

type RoleType string

const (
	RoleDirektur RoleType = "direktur"
	RoleManager  RoleType = "manager"
	RoleSales    RoleType = "sales"
	RoleAdmin    RoleType = "admin"
)

type User struct {
	ID            uint           `gorm:"primaryKey" json:"id"`
	Name          string         `gorm:"size:120;not null" json:"name"`
	Email         string         `gorm:"size:160;uniqueIndex;not null" json:"email"`
	Phone         string         `gorm:"size:40" json:"phone"`
	PasswordHash  string         `gorm:"size:255;not null" json:"-"`
	Role          RoleType       `gorm:"size:30;not null;index" json:"role"`
	Region        string         `gorm:"size:100" json:"region"`
	MonthlyTarget float64        `gorm:"default:0" json:"monthly_target"`
	IsActive      bool           `gorm:"default:true" json:"is_active"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	DeletedAt     gorm.DeletedAt `gorm:"index" json:"-"`
}

type Warehouse struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	Code           string    `gorm:"size:40;uniqueIndex;not null" json:"code"`
	Name           string    `gorm:"size:150;not null" json:"name"`
	Address        string    `gorm:"size:255" json:"address"`
	AccurateID     string    `gorm:"size:80;index" json:"accurate_id"`
	IsActive       bool      `gorm:"default:true" json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Product struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	SKU           string    `gorm:"size:60;uniqueIndex;not null" json:"sku"`
	Name          string    `gorm:"size:180;not null" json:"name"`
	Category      string    `gorm:"size:80" json:"category"`
	Unit          string    `gorm:"size:30;default:'Zak'" json:"unit"`
	SellPrice     float64   `gorm:"not null" json:"sell_price"`
	HPP           float64   `gorm:"not null" json:"hpp"`
	Stock         int       `gorm:"default:0" json:"stock"`
	MinStock      int       `gorm:"default:20" json:"min_stock"`
	WarehouseID   uint      `json:"warehouse_id"`
	WarehouseName string    `gorm:"size:120" json:"warehouse_name"`
	AccurateID    string     `gorm:"size:80;index" json:"accurate_id"`
	LastSyncedAt  *time.Time `json:"last_synced_at"`
	IsActive      bool       `gorm:"default:true" json:"is_active"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type PriceHistory struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	ProductID    uint      `gorm:"index;not null" json:"product_id"`
	ProductSKU   string    `gorm:"size:60" json:"product_sku"`
	ProductName  string    `gorm:"size:180" json:"product_name"`
	Source       string    `gorm:"size:60" json:"source"` // Atur Harga | Restock Gudang
	OldSellPrice float64   `json:"old_sell_price"`
	NewSellPrice float64   `json:"new_sell_price"`
	OldHPP       float64   `json:"old_hpp"`
	NewHPP       float64   `json:"new_hpp"`
	MarginPct    float64   `json:"margin_pct"`
	ActorName    string    `gorm:"size:120" json:"actor_name"`
	Notes        string    `gorm:"size:400" json:"notes"`
	CreatedAt    time.Time `gorm:"index" json:"created_at"`
}

type StockMutation struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	ProductID    uint      `gorm:"index;not null" json:"product_id"`
	ProductSKU   string    `gorm:"size:60" json:"product_sku"`
	ProductName  string    `gorm:"size:180" json:"product_name"`
	MutationType string    `gorm:"size:40" json:"mutation_type"` // restock | adjustment_out | opname
	QtyChange    int       `json:"qty_change"`
	StockBefore  int       `json:"stock_before"`
	StockAfter   int       `json:"stock_after"`
	BatchHPP     float64   `json:"batch_hpp"`
	ReferenceNo  string    `gorm:"size:120" json:"reference_no"`
	ActorName    string    `gorm:"size:120" json:"actor_name"`
	CreatedAt    time.Time `gorm:"index" json:"created_at"`
}

type Kiosk struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	Code          string     `gorm:"size:50;uniqueIndex;not null" json:"code"`
	Name          string     `gorm:"size:180;not null" json:"name"`
	OwnerName     string     `gorm:"size:120" json:"owner_name"`
	Phone         string     `gorm:"size:40" json:"phone"`
	Address       string     `gorm:"size:255" json:"address"`
	City          string     `gorm:"size:100" json:"city"`
	Area          string     `gorm:"size:120" json:"area"`
	CreditLimit   float64    `gorm:"default:50000000" json:"credit_limit"`
	ARBalance     float64    `gorm:"default:0" json:"ar_balance"`
	Latitude      float64    `json:"latitude"`
	Longitude     float64    `json:"longitude"`
	AssignedSales uint       `json:"assigned_sales_id"`
	AccurateID    string     `gorm:"size:80;index" json:"accurate_id"`
	LastSyncedAt  *time.Time `json:"last_synced_at"`
	IsActive      bool       `gorm:"default:true" json:"is_active"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type Vendor struct {
	ID              uint       `gorm:"primaryKey" json:"id"`
	Code            string     `gorm:"size:50;uniqueIndex;not null" json:"code"`
	Name            string     `gorm:"size:180;not null" json:"name"`
	VendorType      string     `gorm:"size:30;default:'supplier'" json:"vendor_type"` // supplier | ekspedisi
	Category        string     `gorm:"size:100" json:"category"`
	ContactName     string     `gorm:"size:120" json:"contact_name"`
	Phone           string     `gorm:"size:40" json:"phone"`
	City            string     `gorm:"size:100" json:"city"`
	Address         string     `gorm:"size:255" json:"address"`
	DefaultTermDays int        `gorm:"default:14" json:"default_term_days"`
	BankAccount     string     `gorm:"size:200" json:"bank_account"`
	Notes           string     `gorm:"size:400" json:"notes"`
	APBalance       float64    `gorm:"default:0" json:"ap_balance"`
	AccurateID      string     `gorm:"size:80;index" json:"accurate_id"`
	LastSyncedAt    *time.Time `json:"last_synced_at"`
	IsActive        bool       `gorm:"default:true" json:"is_active"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type OrderStatus string

const (
	OrderDraft     OrderStatus = "draft"
	OrderPending   OrderStatus = "pending_approval"
	OrderApproved  OrderStatus = "approved"
	OrderSynced    OrderStatus = "synced_accurate"
	OrderShipped   OrderStatus = "shipped"
	OrderCompleted OrderStatus = "completed"
	OrderRejected  OrderStatus = "rejected"
)

type SalesOrder struct {
	ID                 uint             `gorm:"primaryKey" json:"id"`
	OrderNo            string           `gorm:"size:60;uniqueIndex;not null" json:"order_no"`
	KioskID            uint             `gorm:"index;not null" json:"kiosk_id"`
	Kiosk              *Kiosk           `gorm:"foreignKey:KioskID" json:"kiosk,omitempty"`
	SalesID            uint             `gorm:"index;not null" json:"sales_id"`
	Sales              *User            `gorm:"foreignKey:SalesID" json:"sales,omitempty"`
	WarehouseID        uint             `json:"warehouse_id"`
	OrderDate          time.Time        `gorm:"index" json:"order_date"`
	DueDate            time.Time        `gorm:"index" json:"due_date"`
	ReceivedAt         *time.Time       `json:"received_at"`
	PaymentTermDays    int              `gorm:"default:14" json:"payment_term_days"`
	Status             OrderStatus      `gorm:"size:30;index;default:'pending_approval'" json:"status"`
	ShippingStatus     string           `gorm:"size:30;index;default:'menunggu'" json:"shipping_status"` // menunggu | diproses | dikirim | selesai
	PaymentStatus      string           `gorm:"size:30;index;default:'belum_lunas'" json:"payment_status"` // menunggu | belum_lunas | parsial | lunas | dibatalkan
	Subtotal           float64          `json:"subtotal"`
	PaidAmount         float64          `gorm:"default:0" json:"paid_amount"`
	RemainingAmount    float64          `gorm:"default:0" json:"remaining_amount"`
	TotalHPP           float64          `json:"total_hpp"`
	EstimatedProfit    float64          `json:"estimated_profit"`
	ExpeditionName     string           `gorm:"size:120" json:"expedition_name"`
	ExpeditionRef      string           `gorm:"size:80" json:"expedition_ref"`
	ExpeditionCost     float64          `gorm:"default:0" json:"expedition_cost"`
	Notes              string           `gorm:"size:500" json:"notes"`
	DeliveryNotes      string           `gorm:"size:500" json:"delivery_notes"`
	DeliveryLat        float64          `json:"delivery_lat"`
	DeliveryLng        float64          `json:"delivery_lng"`
	DeliveryPhotoURL   string           `gorm:"size:255" json:"delivery_photo_url"`
	AccurateSONo       string           `gorm:"size:80" json:"accurate_so_no"`
	AccurateSyncStatus string           `gorm:"size:30;default:'not_synced'" json:"accurate_sync_status"`
	AccurateSyncedAt   *time.Time       `json:"accurate_synced_at"`
	ApprovedBy         *uint            `json:"approved_by"`
	ApprovedAt         *time.Time       `json:"approved_at"`
	Latitude           float64          `json:"latitude"`
	Longitude          float64          `json:"longitude"`
	Items              []SalesOrderItem `gorm:"foreignKey:SalesOrderID;constraint:OnDelete:CASCADE" json:"items"`
	Payments           []OrderPayment   `gorm:"foreignKey:SalesOrderID;constraint:OnDelete:CASCADE" json:"payments"`
	CreatedAt          time.Time        `json:"created_at"`
	UpdatedAt          time.Time        `json:"updated_at"`
}

type OrderPayment struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	SalesOrderID  uint      `gorm:"index;not null" json:"sales_order_id"`
	StageNo       int       `json:"stage_no"`
	Amount        float64   `gorm:"not null" json:"amount"`
	PaymentMethod string    `gorm:"size:40;default:'Transfer Bank'" json:"payment_method"` // Transfer Bank | Tunai
	ReceiverName  string    `gorm:"size:120" json:"receiver_name"`
	IsCrossSales  bool      `gorm:"default:false" json:"is_cross_sales"`
	Notes         string    `gorm:"size:400" json:"notes"`
	BalanceBefore float64   `json:"balance_before"`
	BalanceAfter  float64   `json:"balance_after"`
	Latitude      float64   `json:"latitude"`
	Longitude     float64   `json:"longitude"`
	PaidAt        time.Time `json:"paid_at"`
	CreatedAt     time.Time `json:"created_at"`
}

type SalesOrderItem struct {
	ID           uint    `gorm:"primaryKey" json:"id"`
	SalesOrderID uint    `gorm:"index;not null" json:"sales_order_id"`
	ProductID    uint    `gorm:"not null" json:"product_id"`
	ProductSKU   string  `gorm:"size:60" json:"product_sku"`
	ProductName  string  `gorm:"size:180" json:"product_name"`
	Unit         string  `gorm:"size:30" json:"unit"`
	Qty          int     `gorm:"not null" json:"qty"`
	UnitPrice    float64 `gorm:"not null" json:"unit_price"`
	HPPSnapshot  float64 `gorm:"not null" json:"hpp_snapshot"`
	LineTotal    float64 `gorm:"not null" json:"line_total"`
	LineHPP      float64 `gorm:"not null" json:"line_hpp"`
}

type InvoiceAR struct {
	ID            uint       `gorm:"primaryKey" json:"id"`
	InvoiceNo     string     `gorm:"size:60;uniqueIndex;not null" json:"invoice_no"`
	SalesOrderID  *uint      `json:"sales_order_id"`
	KioskID       uint       `gorm:"index;not null" json:"kiosk_id"`
	Kiosk         *Kiosk     `gorm:"foreignKey:KioskID" json:"kiosk,omitempty"`
	SalesID       uint       `gorm:"index" json:"sales_id"`
	Sales         *User      `gorm:"foreignKey:SalesID" json:"sales,omitempty"`
	InvoiceDate   time.Time  `json:"invoice_date"`
	DueDate       time.Time  `gorm:"index" json:"due_date"`
	Amount        float64    `json:"amount"`
	PaidAmount    float64    `json:"paid_amount"`
	Remaining     float64    `json:"remaining"`
	Status        string     `gorm:"size:30;index" json:"status"` // unpaid | partial | paid | overdue
	AccurateInvID string     `gorm:"size:80" json:"accurate_inv_id"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type CashCollection struct {
	ID              uint       `gorm:"primaryKey" json:"id"`
	ReceiptNo       string     `gorm:"size:60;uniqueIndex;not null" json:"receipt_no"`
	InvoiceARID     *uint      `json:"invoice_ar_id"`
	KioskID         uint       `gorm:"index;not null" json:"kiosk_id"`
	Kiosk           *Kiosk     `gorm:"foreignKey:KioskID" json:"kiosk,omitempty"`
	SalesID         uint       `gorm:"index;not null" json:"sales_id"`
	Sales           *User      `gorm:"foreignKey:SalesID" json:"sales,omitempty"`
	Amount          float64    `gorm:"not null" json:"amount"`
	PaymentMethod   string     `gorm:"size:30;default:'cash'" json:"payment_method"` // cash | transfer
	CollectedAt     time.Time  `gorm:"index" json:"collected_at"`
	DepositStatus   string     `gorm:"size:30;index;default:'held_by_sales'" json:"deposit_status"` // held_by_sales | submitted | verified
	DepositProofURL string     `gorm:"size:255" json:"deposit_proof_url"`
	DepositedAt     *time.Time `json:"deposited_at"`
	VerifiedBy      *uint      `json:"verified_by"`
	VerifiedAt      *time.Time `json:"verified_at"`
	Notes           string     `gorm:"size:300" json:"notes"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type PayableAP struct {
	ID             uint             `gorm:"primaryKey" json:"id"`
	BillNo         string           `gorm:"size:60;uniqueIndex;not null" json:"bill_no"`
	VendorID       uint             `gorm:"index;not null" json:"vendor_id"`
	Vendor         *Vendor          `gorm:"foreignKey:VendorID" json:"vendor,omitempty"`
	VendorType     string           `gorm:"size:30;default:'supplier'" json:"vendor_type"` // supplier | ekspedisi
	SourceLabel    string           `gorm:"size:80;default:'Accurate Online'" json:"source_label"`
	ReferenceText  string           `gorm:"size:255" json:"reference_text"`
	BillDate       time.Time        `json:"bill_date"`
	DueDate        time.Time        `gorm:"index" json:"due_date"`
	Amount         float64          `json:"amount"`
	PaidAmount     float64          `json:"paid_amount"`
	Remaining      float64          `json:"remaining"`
	Status         string           `gorm:"size:30;index" json:"status"` // belum_lunas | parsial | lunas
	ApprovalStatus string           `gorm:"size:30;default:'auto'" json:"approval_status"` // auto | pending | approved
	ApprovedBy     *uint            `json:"approved_by"`
	ApprovedByName string           `gorm:"size:120" json:"approved_by_name"`
	ApprovedAt     *time.Time       `json:"approved_at"`
	Notes          string           `gorm:"size:300" json:"notes"`
	AccurateAPID   string           `gorm:"size:80" json:"accurate_ap_id"`
	Payments       []PayablePayment `gorm:"foreignKey:PayableAPID;constraint:OnDelete:CASCADE" json:"payments"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
}

type PayablePayment struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	PayableAPID   uint      `gorm:"index;not null" json:"payable_ap_id"`
	Amount        float64   `gorm:"not null" json:"amount"`
	PaymentMethod string    `gorm:"size:40;default:'Transfer Bank'" json:"payment_method"`
	ReferenceNo   string    `gorm:"size:100" json:"reference_no"`
	ProofURL      string    `gorm:"size:255" json:"proof_url"`
	PaidByName    string    `gorm:"size:120" json:"paid_by_name"`
	Notes         string    `gorm:"size:300" json:"notes"`
	PaidAt        time.Time `json:"paid_at"`
	CreatedAt     time.Time `json:"created_at"`
}

type SalesVisit struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	SalesID    uint       `gorm:"index;not null" json:"sales_id"`
	Sales      *User      `gorm:"foreignKey:SalesID" json:"sales,omitempty"`
	KioskID    uint       `gorm:"index;not null" json:"kiosk_id"`
	Kiosk      *Kiosk     `gorm:"foreignKey:KioskID" json:"kiosk,omitempty"`
	CheckInAt  time.Time  `gorm:"index" json:"check_in_at"`
	CheckOutAt *time.Time `json:"check_out_at"`
	Latitude   float64    `json:"latitude"`
	Longitude  float64    `json:"longitude"`
	PhotoURL   string     `gorm:"size:255" json:"photo_url"`
	Purpose    string     `gorm:"size:120" json:"purpose"` // order | collection | survey
	Notes      string     `gorm:"size:500" json:"notes"`
	CreatedAt  time.Time  `json:"created_at"`
}

type AccurateConfig struct {
	ID               uint       `gorm:"primaryKey" json:"id"`
	Mode             string     `gorm:"size:40;default:'mock'" json:"mode"` // mock | accurate_online | accurate_5_bridge
	CompanyDBName    string     `gorm:"size:150" json:"company_db_name"`
	ClientID         string     `gorm:"size:200" json:"client_id"`
	ClientSecret     string     `gorm:"size:255" json:"-"`
	HasClientSecret  bool       `gorm:"-" json:"has_client_secret"`
	RedirectURI      string     `gorm:"size:255" json:"redirect_uri"`
	Host             string     `gorm:"size:200" json:"host"`
	SessionID        string     `gorm:"size:255" json:"-"`
	AccessToken      string     `gorm:"type:text" json:"-"`
	RefreshToken     string     `gorm:"type:text" json:"-"`
	FirebirdDSN      string     `gorm:"size:255" json:"firebird_dsn"`
	DesktopUsername  string     `gorm:"size:100" json:"desktop_username"`
	DesktopPassword  string     `gorm:"size:255" json:"-"`
	HasDesktopPass   bool       `gorm:"-" json:"has_desktop_password"`
	AutoSyncMinutes  int        `gorm:"default:15" json:"auto_sync_minutes"`
	IsConnected      bool       `gorm:"default:true" json:"is_connected"`
	LastSyncAt       *time.Time `json:"last_sync_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

type AccurateSyncLog struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	AdapterMode  string    `gorm:"size:40" json:"adapter_mode"`
	Direction    string    `gorm:"size:20" json:"direction"` // pull | push
	Entity       string    `gorm:"size:60" json:"entity"`    // item | kiosk | vendor | sales_order | ar_ap
	Status       string    `gorm:"size:20" json:"status"`    // success | failed
	RecordsCount int       `json:"records_count"`
	Message      string    `gorm:"size:500" json:"message"`
	CreatedAt    time.Time `json:"created_at"`
}

type AuditLog struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserID    *uint     `json:"user_id"`
	UserName  string    `gorm:"size:120" json:"user_name"`
	UserRole  string    `gorm:"size:30" json:"user_role"`
	Action    string    `gorm:"size:80;index" json:"action"`
	Entity    string    `gorm:"size:80" json:"entity"`
	EntityID  string    `gorm:"size:60" json:"entity_id"`
	Detail    string    `gorm:"size:500" json:"detail"`
	IPAddress string    `gorm:"size:60" json:"ip_address"`
	CreatedAt time.Time `gorm:"index" json:"created_at"`
}

type AppRelease struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	VersionName  string    `gorm:"size:40;not null" json:"version_name"`
	VersionCode  int       `gorm:"not null" json:"version_code"`
	FileName     string    `gorm:"size:180;not null" json:"file_name"`
	FilePath     string    `gorm:"size:255;not null" json:"-"`
	FileSize     int64     `json:"file_size"`
	ReleaseNotes string    `gorm:"type:text" json:"release_notes"`
	MinRequired  bool      `gorm:"default:false" json:"min_required"`
	IsLatest     bool      `gorm:"default:true;index" json:"is_latest"`
	UploadedBy   string    `gorm:"size:120" json:"uploaded_by"`
	DownloadURL  string    `gorm:"-" json:"download_url"`
	CreatedAt    time.Time `json:"created_at"`
}

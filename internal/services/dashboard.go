package services

import (
	"math"
	"time"

	"santani-sfa-api/internal/models"

	"gorm.io/gorm"
)

type CashDepositAlert struct {
	SalesID     uint    `json:"sales_id"`
	SalesName   string  `json:"sales_name"`
	TotalHeld   float64 `json:"total_held"`
	OldestDays  int     `json:"oldest_days"`
	ItemsCount  int     `json:"items_count"`
}

type TrendPoint struct {
	MonthLabel    string  `json:"month_label"`
	OmzetPO       float64 `json:"omzet_po"`
	CashIn        float64 `json:"cash_in"`
	EstGrossProfit float64 `json:"est_gross_profit"`
	MonthlyTarget float64 `json:"monthly_target"`
}

type ExecutiveDashboard struct {
	PeriodLabel            string             `json:"period_label"`
	OmzetThisMonth         float64            `json:"omzet_this_month"`
	OrdersCountThisMonth   int64              `json:"orders_count_this_month"`
	MonthlyTarget          float64            `json:"monthly_target"`
	TargetAchievementPct   float64            `json:"target_achievement_pct"`
	CashInTwoMonths        float64            `json:"cash_in_two_months"`
	CashInTargetPct        float64            `json:"cash_in_target_pct"`
	CashInVsOmzetPct       float64            `json:"cash_in_vs_omzet_pct"`
	EstGrossProfit         float64            `json:"est_gross_profit"`
	TotalHPPThisMonth      float64            `json:"total_hpp_this_month"`
	GrossMarginPct         float64            `json:"gross_margin_pct"`
	ProfitDeltaVsPrev      float64            `json:"profit_delta_vs_prev"`
	ProfitDeltaPct         float64            `json:"profit_delta_pct"`
	OmzetDeltaPct          float64            `json:"omzet_delta_pct"`
	CashPosition           float64            `json:"cash_position"`
	TotalAR                float64            `json:"total_ar"`
	OverdueAR              float64            `json:"overdue_ar"`
	OverdueARCount         int64              `json:"overdue_ar_count"`
	TotalAP                float64            `json:"total_ap"`
	OverdueAPCount         int64              `json:"overdue_ap_count"`
	PendingApprovalsCount  int64              `json:"pending_approvals_count"`
	LowStockCount          int64              `json:"low_stock_count"`
	CashDepositAlerts      []CashDepositAlert `json:"cash_deposit_alerts"`
	TotalCashHeldAlert     float64            `json:"total_cash_held_alert"`
	TrendThreeMonths       []TrendPoint       `json:"trend_three_months"`
}

func BuildExecutiveDashboard(db *gorm.DB) (*ExecutiveDashboard, error) {
	now := time.Now()
	startThisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	startPrevMonth := startThisMonth.AddDate(0, -1, 0)
	startTwoMonthsAgo := startThisMonth.AddDate(0, -2, 0)

	// Monthly target = sum of active sales monthly targets
	var monthlyTarget float64
	db.Model(&models.User{}).Where("role = ? AND is_active = ?", models.RoleSales, true).
		Select("COALESCE(SUM(monthly_target), 0)").Scan(&monthlyTarget)
	if monthlyTarget == 0 {
		monthlyTarget = 315000000
	}

	// Current month PO stats (non-rejected)
	var curOrders []models.SalesOrder
	db.Where("order_date >= ? AND status != ?", startThisMonth, models.OrderRejected).Find(&curOrders)
	var omzetCur, hppCur, profitCur float64
	for _, o := range curOrders {
		omzetCur += o.Subtotal
		hppCur += o.TotalHPP
		profitCur += o.EstimatedProfit
	}

	// Previous month PO stats
	var prevOrders []models.SalesOrder
	db.Where("order_date >= ? AND order_date < ? AND status != ?", startPrevMonth, startThisMonth, models.OrderRejected).Find(&prevOrders)
	var omzetPrev, profitPrev float64
	for _, o := range prevOrders {
		omzetPrev += o.Subtotal
		profitPrev += o.EstimatedProfit
	}

	// Cash-In 2 months (verified deposits)
	var cashIn2M float64
	db.Model(&models.CashCollection{}).
		Where("collected_at >= ? AND deposit_status = ?", startPrevMonth, "verified").
		Select("COALESCE(SUM(amount), 0)").Scan(&cashIn2M)

	// AR stats
	var totalAR, overdueAR float64
	var overdueARCount int64
	db.Model(&models.InvoiceAR{}).Where("remaining > 0").Select("COALESCE(SUM(remaining), 0)").Scan(&totalAR)
	db.Model(&models.InvoiceAR{}).Where("status = ? AND remaining > 0", "overdue").Select("COALESCE(SUM(remaining), 0)").Scan(&overdueAR)
	db.Model(&models.InvoiceAR{}).Where("status = ? AND remaining > 0", "overdue").Count(&overdueARCount)

	// AP stats
	var totalAP float64
	var overdueAPCount, pendingAPCount, pendingPOCount int64
	db.Model(&models.PayableAP{}).Where("remaining > 0").Select("COALESCE(SUM(remaining), 0)").Scan(&totalAP)
	db.Model(&models.PayableAP{}).Where("due_date < ? AND remaining > 0", now).Count(&overdueAPCount)
	db.Model(&models.PayableAP{}).Where("approval_status = ? AND remaining > 0", "pending").Count(&pendingAPCount)
	db.Model(&models.SalesOrder{}).Where("status = ?", models.OrderPending).Count(&pendingPOCount)

	// Low stock count
	var lowStockCount int64
	db.Model(&models.Product{}).Where("stock <= min_stock AND is_active = ?", true).Count(&lowStockCount)

	// Cash Deposit >2 Days Alerts
	var heldCollections []models.CashCollection
	cutoff := now.Add(-48 * time.Hour)
	db.Preload("Sales").Where("deposit_status = ? AND collected_at <= ?", "held_by_sales", cutoff).Find(&heldCollections)

	alertMap := map[uint]*CashDepositAlert{}
	var totalHeldAlert float64
	for _, c := range heldCollections {
		days := int(math.Floor(now.Sub(c.CollectedAt).Hours() / 24))
		if days < 2 {
			days = 2
		}
		name := "Sales"
		if c.Sales != nil {
			name = c.Sales.Name
		}
		entry, ok := alertMap[c.SalesID]
		if !ok {
			entry = &CashDepositAlert{SalesID: c.SalesID, SalesName: name, OldestDays: days}
			alertMap[c.SalesID] = entry
		}
		entry.TotalHeld += c.Amount
		entry.ItemsCount++
		if days > entry.OldestDays {
			entry.OldestDays = days
		}
		totalHeldAlert += c.Amount
	}
	var alerts []CashDepositAlert
	for _, a := range alertMap {
		alerts = append(alerts, *a)
	}

	// 3-month trend
	months := []time.Time{startTwoMonthsAgo, startPrevMonth, startThisMonth}
	var trend []TrendPoint
	for _, mStart := range months {
		mEnd := mStart.AddDate(0, 1, 0)
		var mOmzet, mProfit, mCash float64
		db.Model(&models.SalesOrder{}).
			Where("order_date >= ? AND order_date < ? AND status != ?", mStart, mEnd, models.OrderRejected).
			Select("COALESCE(SUM(subtotal), 0)").Scan(&mOmzet)
		db.Model(&models.SalesOrder{}).
			Where("order_date >= ? AND order_date < ? AND status != ?", mStart, mEnd, models.OrderRejected).
			Select("COALESCE(SUM(estimated_profit), 0)").Scan(&mProfit)
		db.Model(&models.CashCollection{}).
			Where("collected_at >= ? AND collected_at < ? AND deposit_status = ?", mStart, mEnd, "verified").
			Select("COALESCE(SUM(amount), 0)").Scan(&mCash)
		trend = append(trend, TrendPoint{
			MonthLabel:     mStart.Format("Jan 2006"),
			OmzetPO:        mOmzet,
			CashIn:         mCash,
			EstGrossProfit: mProfit,
			MonthlyTarget:  monthlyTarget,
		})
	}

	marginPct := 0.0
	if omzetCur > 0 {
		marginPct = round1((profitCur / omzetCur) * 100)
	}
	targetPct := 0.0
	if monthlyTarget > 0 {
		targetPct = round1((omzetCur / monthlyTarget) * 100)
	}
	cashInTargetPct := 0.0
	if monthlyTarget > 0 {
		cashInTargetPct = round1((cashIn2M / (monthlyTarget * 2)) * 100)
	}
	omzet2M := omzetCur + omzetPrev
	cashInVsOmzetPct := 0.0
	if omzet2M > 0 {
		cashInVsOmzetPct = round1((cashIn2M / omzet2M) * 100)
	}
	profitDelta := profitCur - profitPrev
	profitDeltaPct := 0.0
	if profitPrev > 0 {
		profitDeltaPct = round1((profitDelta / profitPrev) * 100)
	}
	omzetDeltaPct := 0.0
	if omzetPrev > 0 {
		omzetDeltaPct = round1(((omzetCur - omzetPrev) / omzetPrev) * 100)
	}

	return &ExecutiveDashboard{
		PeriodLabel:           now.Format("Jan 2006"),
		OmzetThisMonth:        omzetCur,
		OrdersCountThisMonth:  int64(len(curOrders)),
		MonthlyTarget:         monthlyTarget,
		TargetAchievementPct:  targetPct,
		CashInTwoMonths:       cashIn2M,
		CashInTargetPct:       cashInTargetPct,
		CashInVsOmzetPct:      cashInVsOmzetPct,
		EstGrossProfit:        profitCur,
		TotalHPPThisMonth:     hppCur,
		GrossMarginPct:        marginPct,
		ProfitDeltaVsPrev:     profitDelta,
		ProfitDeltaPct:        profitDeltaPct,
		OmzetDeltaPct:         omzetDeltaPct,
		CashPosition:          totalAR - totalAP,
		TotalAR:               totalAR,
		OverdueAR:             overdueAR,
		OverdueARCount:        overdueARCount,
		TotalAP:               totalAP,
		OverdueAPCount:        overdueAPCount,
		PendingApprovalsCount: pendingAPCount + pendingPOCount,
		LowStockCount:         lowStockCount,
		CashDepositAlerts:     alerts,
		TotalCashHeldAlert:    totalHeldAlert,
		TrendThreeMonths:      trend,
	}, nil
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

package http

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"time"

	"FlashHelper/internal/domain"

	"github.com/gin-gonic/gin"
)

type QueryService interface {
	Detail(context.Context, domain.Session, int64) (domain.HelpRequest, error)
	List(context.Context, domain.Session, domain.RequestFilter) (domain.RequestList, error)
	Wallet(context.Context, domain.Session, domain.Page) (domain.PointsWallet, error)
	Contacts(context.Context, domain.Session, domain.Page) (domain.ContactList, error)
}
type QueryHandler struct{ service QueryService }

func NewQueryHandler(service QueryService) *QueryHandler { return &QueryHandler{service: service} }

func readQuery(c *gin.Context, allowed ...string) (url.Values, error) {
	query, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		return nil, invalidInput("Invalid query parameters.")
	}
	for name, values := range query {
		if !slices.Contains(allowed, name) || len(values) != 1 || values[0] == "" {
			return nil, invalidInput("Use supported query parameters once, with nonempty values.")
		}
	}
	return query, nil
}
func queryPage(query url.Values) (domain.Page, error) {
	p, err := ParsePagination(query)
	return domain.Page{Limit: p.Limit, Offset: p.Offset}, err
}

func (h *QueryHandler) Detail(c *gin.Context) {
	if _, err := readQuery(c); err != nil {
		WriteError(c, err)
		return
	}
	id, err := ParseID(c.Param("request_id"))
	if err != nil {
		WriteError(c, err)
		return
	}
	r, err := h.service.Detail(c.Request.Context(), c.MustGet(sessionKey).(domain.Session), id)
	if err != nil {
		WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, requestResponse(r))
}

func (h *QueryHandler) List(c *gin.Context) {
	query, err := readQuery(c, "scope", "campus", "location_id", "category", "status", "limit", "offset")
	if err != nil {
		WriteError(c, err)
		return
	}
	page, err := queryPage(query)
	if err != nil {
		WriteError(c, err)
		return
	}
	filter := domain.RequestFilter{Scope: "nearby", Campus: query.Get("campus"), Category: query.Get("category"), Status: query.Get("status"), Page: page}
	if values, ok := query["scope"]; ok {
		filter.Scope = values[0]
	}
	if value, ok := query["location_id"]; ok {
		filter.LocationID, err = ParseID(value[0])
		if err != nil {
			WriteError(c, err)
			return
		}
	}
	if err := filter.Validate(); err != nil {
		WriteError(c, err)
		return
	}
	result, err := h.service.List(c.Request.Context(), c.MustGet(sessionKey).(domain.Session), filter)
	if err != nil {
		WriteError(c, err)
		return
	}
	items := make([]helpRequestResponse, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, requestResponse(item))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": result.Total})
}

type pointTransactionResponse struct {
	ID          int64     `json:"id"`
	RequestID   *int64    `json:"request_id"`
	Description string    `json:"description"`
	Amount      int       `json:"amount"`
	Type        string    `json:"type"`
	CreatedAt   time.Time `json:"created_at"`
}
type pointsWalletResponse struct {
	Balance           int                        `json:"balance"`
	RequestCost       int                        `json:"request_cost"`
	HelpedCount       int                        `json:"helped_count"`
	RequestedCount    int                        `json:"requested_count"`
	Transactions      []pointTransactionResponse `json:"transactions"`
	TotalTransactions int                        `json:"total_transactions"`
}

func (h *QueryHandler) Wallet(c *gin.Context) {
	query, err := readQuery(c, "limit", "offset")
	if err != nil {
		WriteError(c, err)
		return
	}
	page, err := queryPage(query)
	if err != nil {
		WriteError(c, err)
		return
	}
	wallet, err := h.service.Wallet(c.Request.Context(), c.MustGet(sessionKey).(domain.Session), page)
	if err != nil {
		WriteError(c, err)
		return
	}
	items := make([]pointTransactionResponse, 0, len(wallet.Transactions))
	for _, p := range wallet.Transactions {
		items = append(items, pointTransactionResponse{ID: p.ID, RequestID: p.RequestID, Description: p.Description, Amount: p.Amount, Type: p.Type, CreatedAt: p.CreatedAt.UTC()})
	}
	c.JSON(http.StatusOK, pointsWalletResponse{Balance: wallet.Balance, RequestCost: domain.RequestPoints, HelpedCount: wallet.HelpedCount, RequestedCount: wallet.RequestedCount, Transactions: items, TotalTransactions: wallet.TotalTransactions})
}

func publicUserView(u domain.PublicUser) publicUserResponse {
	name := u.DisplayName
	if u.Deleted {
		name = "Tài khoản đã xóa"
	}
	return publicUserResponse{ID: u.ID, DisplayName: name, IsVerified: !u.Deleted, RatingAverage: u.RatingAverage, RatingCount: u.RatingCount}
}

func (h *QueryHandler) Contacts(c *gin.Context) {
	query, err := readQuery(c, "limit", "offset")
	if err != nil {
		WriteError(c, err)
		return
	}
	page, err := queryPage(query)
	if err != nil {
		WriteError(c, err)
		return
	}
	contacts, err := h.service.Contacts(c.Request.Context(), c.MustGet(sessionKey).(domain.Session), page)
	if err != nil {
		WriteError(c, err)
		return
	}
	items := make([]publicUserResponse, 0, len(contacts.Items))
	for _, user := range contacts.Items {
		items = append(items, publicUserView(user))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": contacts.Total})
}

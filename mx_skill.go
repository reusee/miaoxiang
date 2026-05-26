// 妙想金融技能 Go 客户端库
// 直接通过 HTTP 调用东方财富妙想 API，提供数据查询、资讯搜索、智能选股、自选管理和模拟交易能力。
package miaoxiang

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	DefaultBaseURL = "https://mkapi2.dfcfs.com/finskillshub"
	DefaultTimeout = 30 * time.Second
)

// Client 是妙想 API 的统一客户端
type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
}

// NewClient 创建一个新的妙想客户端
func NewClient(apiKey string) *Client {
	return &Client{
		apiKey:  apiKey,
		baseURL: DefaultBaseURL,
		httpClient: &http.Client{
			Timeout: DefaultTimeout,
		},
	}
}

// WithBaseURL 可用于覆盖基础 URL（如测试场景）
func (c *Client) WithBaseURL(url string) *Client {
	c.baseURL = url
	return c
}

// doPost 封装 POST 请求，自动设置 apikey 与 Content-Type
func (c *Client) doPost(ctx context.Context, path string, body any) ([]byte, error) {
	url := c.baseURL + path
	reqBody, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("apikey", c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(respBody))
	}
	return respBody, nil
}

// requestAndUnmarshal 是 doPost + JSON 解析的快捷方法
func (c *Client) requestAndUnmarshal(ctx context.Context, path string, reqBody, respValue any) error {
	data, err := c.doPost(ctx, path, reqBody)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, respValue)
}

// ------- mx-data: 金融数据查询 -------

// QueryRequest 是 /api/claw/query 的请求体
type QueryRequest struct {
	ToolQuery string `json:"toolQuery"`
}

// QueryResponse 是查询接口的顶层响应
type QueryResponse struct {
	Status  int             `json:"status"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// Query 发起一次金融数据查询
func (c *Client) Query(ctx context.Context, query string) (*QueryResponse, error) {
	var resp QueryResponse
	if err := c.requestAndUnmarshal(ctx, "/api/claw/query", &QueryRequest{ToolQuery: query}, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// QueryResult 解析 QueryResponse 中的核心数据
func (r *QueryResponse) QueryResult() (*QueryResultData, error) {
	if r.Status != 0 {
		return nil, fmt.Errorf("api error: status=%d message=%s", r.Status, r.Message)
	}
	var wrapper struct {
		Data struct {
			SearchDataResultDTO QueryResultData `json:"searchDataResultDTO"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.Data, &wrapper); err != nil {
		return nil, fmt.Errorf("parse query data: %w", err)
	}
	return &wrapper.Data.SearchDataResultDTO, nil
}

// QueryResultData 表示查询结果的核心数据
type QueryResultData struct {
	QuestionID       string         `json:"questionId"`
	DataTableDTOList []DataTableDTO `json:"dataTableDTOList"`
	RawDataTableList []DataTableDTO `json:"rawDataTableDTOList"`
	EntityTagDTOList []EntityTagDTO `json:"entityTagDTOList"`
	Condition        any            `json:"condition"`
}

// DataTableDTO 是单个指标数据表格
type DataTableDTO struct {
	Code           string            `json:"code"`
	EntityName     string            `json:"entityName"`
	Title          string            `json:"title"`
	Table          map[string]any    `json:"table"`
	RawTable       map[string]any    `json:"rawTable"`
	NameMap        map[string]string `json:"nameMap"`
	IndicatorOrder []string          `json:"indicatorOrder"`
	DataType       string            `json:"dataType"`
	DataTableType  string            `json:"dataTableType"`
	Field          FieldMeta         `json:"field"`
	EntityTagDTO   EntityTagDTO      `json:"entityTagDTO"`
}

// FieldMeta 指标元信息
type FieldMeta struct {
	ReturnCode       string `json:"returnCode"`
	ReturnName       string `json:"returnName"`
	ReturnSourceCode string `json:"returnSourceCode"`
	ReturnSourceName string `json:"returnSourceName"`
	StartDate        string `json:"startDate"`
	EndDate          string `json:"endDate"`
	DateGranularity  string `json:"dateGranularity"`
	ClassCode        string `json:"classCode"`
}

// EntityTagDTO 证券主体属性
type EntityTagDTO struct {
	SecuCode       string `json:"secuCode"`
	MarketChar     string `json:"marketChar"`
	EntityTypeName string `json:"entityTypeName"`
	FullName       string `json:"fullName"`
	EntityID       string `json:"entityId"`
	ClassName      string `json:"className"`
}

// TableToRows 将 DataTableDTO 的表格数据转换为行映射，模拟 Python mx_data.py 的逻辑
func (dto DataTableDTO) TableToRows() ([]map[string]string, []string, error) {
	table := dto.Table
	if table == nil {
		return nil, nil, fmt.Errorf("no table data")
	}
	headNameRaw, ok := table["headName"]
	if !ok {
		return nil, nil, fmt.Errorf("no headName in table")
	}
	headNameList, ok := headNameRaw.([]any)
	if !ok {
		return nil, nil, fmt.Errorf("headName is not list")
	}
	order := dto.IndicatorOrder
	if order == nil {
		order = []string{}
	}
	nameMap := dto.NameMap
	if nameMap == nil {
		nameMap = map[string]string{}
	}
	codeMap := map[string]string{}

	fieldnames := []string{"date"}
	var indicators []string
	for _, key := range order {
		label := formatLabel(key, nameMap, codeMap)
		if label != "" {
			fieldnames = append(fieldnames, label)
			indicators = append(indicators, key)
		}
	}
	rows := make([]map[string]string, 0, len(headNameList))
	for rowIdx, dateVal := range headNameList {
		row := map[string]string{"date": fmt.Sprint(dateVal)}
		for _, key := range indicators {
			label := formatLabel(key, nameMap, codeMap)
			rawVals := table[key]
			if rawVals == nil {
				row[label] = ""
				continue
			}
			if vals, ok := rawVals.([]any); ok {
				if rowIdx < len(vals) {
					row[label] = fmt.Sprint(vals[rowIdx])
				} else {
					row[label] = ""
				}
			} else {
				row[label] = fmt.Sprint(rawVals)
			}
		}
		rows = append(rows, row)
	}
	return rows, fieldnames, nil
}

func formatLabel(key string, nameMap, codeMap map[string]string) string {
	if v, ok := nameMap[key]; ok && v != "" {
		return v
	}
	if v, ok := codeMap[key]; ok && v != "" {
		return v
	}
	if _, err := fmt.Sscanf(key, "%d", new(int)); err == nil {
		return ""
	}
	return key
}

// ------- mx-search: 资讯搜索 -------

// SearchRequest 是 /api/claw/news-search 的请求体
type SearchRequest struct {
	Query string `json:"query"`
}

// SearchResponse 是搜索接口的顶层响应
type SearchResponse struct {
	Status  int             `json:"status"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// Search 执行一次资讯搜索
func (c *Client) Search(ctx context.Context, query string) (*SearchResponse, error) {
	var resp SearchResponse
	if err := c.requestAndUnmarshal(ctx, "/api/claw/news-search", &SearchRequest{Query: query}, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// SearchItem 是一条搜索结果
type SearchItem struct {
	Title           string `json:"title"`
	Content         string `json:"content"`
	Date            string `json:"date"`
	InsName         string `json:"insName"`
	InformationType string `json:"informationType"`
	Rating          string `json:"rating"`
	EntityFullName  string `json:"entityFullName"`
}

// SearchResult 是解析后的搜索结果集合
type SearchResult struct {
	Items []SearchItem
}

// ParseSearchResult 从 SearchResponse 中提取搜索结果
func (r *SearchResponse) ParseSearchResult() (*SearchResult, error) {
	if r.Status != 0 {
		return nil, fmt.Errorf("api error: status=%d message=%s", r.Status, r.Message)
	}
	var wrapper struct {
		Data struct {
			LLMSearchResponse struct {
				Data []SearchItem `json:"data"`
			} `json:"llmSearchResponse"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.Data, &wrapper); err != nil {
		return nil, fmt.Errorf("parse search data: %w", err)
	}
	return &SearchResult{Items: wrapper.Data.LLMSearchResponse.Data}, nil
}

// ------- mx-xuangu: 智能选股 -------

// ScreenRequest 是 /api/claw/stock-screen 的请求体
type ScreenRequest struct {
	Keyword string `json:"keyword"`
}

// ScreenResponse 是选股接口的顶层响应
type ScreenResponse struct {
	Status  int             `json:"status"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// Screen 执行一次智能选股
func (c *Client) ScreenStocks(ctx context.Context, keyword string) (*ScreenResponse, error) {
	var resp ScreenResponse
	if err := c.requestAndUnmarshal(ctx, "/api/claw/stock-screen", &ScreenRequest{Keyword: keyword}, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ColumnDef 是结果集中某一列的定义
type ColumnDef struct {
	Title    string `json:"title"`
	Key      string `json:"key"`
	DateMsg  string `json:"dateMsg"`
	Sortable bool   `json:"sortable"`
	SortWay  string `json:"sortWay"`
}

// ScreenResultData 是解析后的选股结果
type ScreenResultData struct {
	DataList []map[string]any `json:"dataList"`
	Columns  []ColumnDef      `json:"columns"`
	Total    int              `json:"total"`
}

// ParseScreenResult 解析选股响应
func (r *ScreenResponse) ParseScreenResult() (*ScreenResultData, error) {
	if r.Status != 0 {
		return nil, fmt.Errorf("api error: status=%d message=%s", r.Status, r.Message)
	}
	var wrapper struct {
		Data struct {
			Code string `json:"code"`
			Msg  string `json:"msg"`
			Data struct {
				ResultType int `json:"resultType"`
				Result     struct {
					Total       int              `json:"total"`
					TotalRecord int              `json:"totalRecordCount"`
					Columns     []ColumnDef      `json:"columns"`
					DataList    []map[string]any `json:"dataList"`
				} `json:"result"`
				PartialResults string `json:"partialResults"`
			} `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.Data, &wrapper); err != nil {
		return nil, fmt.Errorf("parse screen data: %w", err)
	}
	// 如果 dataList 为空但存在 partialResults，此处仅保留接口，可由调用方进一步解析 Markdown 表格
	return &ScreenResultData{
		DataList: wrapper.Data.Data.Result.DataList,
		Columns:  wrapper.Data.Data.Result.Columns,
		Total:    wrapper.Data.Data.Result.Total,
	}, nil
}

// ------- mx-zixuan: 自选股管理 -------

// SelfSelectGetResponse 是查询自选股的响应
type SelfSelectGetResponse struct {
	Status  int             `json:"status"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// SelfSelectManageResponse 是添加/删除自选股的响应
type SelfSelectManageResponse struct {
	Status  int             `json:"status"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// GetSelfSelect 查询用户的自选股列表
func (c *Client) GetSelfSelect(ctx context.Context) (*SelfSelectGetResponse, error) {
	var resp SelfSelectGetResponse
	if err := c.requestAndUnmarshal(ctx, "/api/claw/self-select/get", struct{}{}, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ManageSelfSelect 通过自然语言指令管理自选股（添加/删除）
func (c *Client) ManageSelfSelect(ctx context.Context, query string) (*SelfSelectManageResponse, error) {
	var resp SelfSelectManageResponse
	body := map[string]string{"query": query}
	if err := c.requestAndUnmarshal(ctx, "/api/claw/self-select/manage", body, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// SelfSelectData 是解析后的自选股数据
type SelfSelectData struct {
	DataList []map[string]any `json:"dataList"`
	Columns  []ColumnDef      `json:"columns"`
}

// ParseSelfSelectData 从 GetSelfSelect 响应中提取数据
func (r *SelfSelectGetResponse) ParseSelfSelectData() (*SelfSelectData, error) {
	if r.Status != 0 && r.Status != 200 {
		return nil, fmt.Errorf("api error: status=%d message=%s", r.Status, r.Message)
	}
	var wrapper struct {
		Data struct {
			AllResults struct {
				Result struct {
					Columns  []ColumnDef      `json:"columns"`
					DataList []map[string]any `json:"dataList"`
				} `json:"result"`
			} `json:"allResults"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.Data, &wrapper); err != nil {
		return nil, fmt.Errorf("parse self-select data: %w", err)
	}
	return &SelfSelectData{
		Columns:  wrapper.Data.AllResults.Result.Columns,
		DataList: wrapper.Data.AllResults.Result.DataList,
	}, nil
}

// ------- mx-moni: 模拟交易 -------

// --- 持仓查询 ---
type PositionsResponse struct {
	Code    int            `json:"code"`
	Message string         `json:"message"`
	Data    *PositionsData `json:"data"`
}

type PositionsData struct {
	TotalAssets   float64    `json:"totalAssets"`
	AvailBalance  float64    `json:"availBalance"`
	TotalPosValue float64    `json:"totalPosValue"`
	PosCount      int        `json:"posCount"`
	PosList       []Position `json:"posList"`
	TotalProfit   float64    `json:"totalProfit"`
}

type Position struct {
	SecCode    string  `json:"secCode"`
	SecName    string  `json:"secName"`
	Count      int64   `json:"count"`
	AvailCount int64   `json:"availCount"`
	Value      float64 `json:"value"`
	Price      float64 `json:"price"`
	Profit     float64 `json:"profit"`
	PosPct     float64 `json:"posPct"`
}

func (c *Client) GetPositions(ctx context.Context) (*PositionsResponse, error) {
	var resp PositionsResponse
	if err := c.requestAndUnmarshal(ctx, "/api/claw/mockTrading/positions", map[string]int{"moneyUnit": 1}, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// --- 买入/卖出 ---
type TradeRequest struct {
	Type           string  `json:"type"` // "buy" or "sell"
	StockCode      string  `json:"stockCode"`
	Price          float64 `json:"price"`
	Quantity       int     `json:"quantity"`
	UseMarketPrice bool    `json:"useMarketPrice"`
}

type TradeResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

func (c *Client) Trade(ctx context.Context, req TradeRequest) (*TradeResponse, error) {
	var resp TradeResponse
	if err := c.requestAndUnmarshal(ctx, "/api/claw/mockTrading/trade", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// --- 撤单 ---
type CancelOrderRequest struct {
	Type      string `json:"type"` // "order" or "all"
	OrderID   string `json:"orderId,omitempty"`
	StockCode string `json:"stockCode,omitempty"`
}

type CancelOrderResponse struct {
	Code    int               `json:"code"`
	Message string            `json:"message"`
	Data    CancelOrderResult `json:"data"`
}

type CancelOrderResult struct {
	Rc          int        `json:"rc"`
	Rmsg        string     `json:"rmsg"`
	CancelCount int        `json:"cancelCount"`
	FailCount   int        `json:"failCount"`
	FailList    []FailItem `json:"failList"`
}

type FailItem struct {
	OrderID string `json:"orderID"`
	Rmsg    string `json:"rmsg"`
}

func (c *Client) CancelOrder(ctx context.Context, req CancelOrderRequest) (*CancelOrderResponse, error) {
	var resp CancelOrderResponse
	if err := c.requestAndUnmarshal(ctx, "/api/claw/mockTrading/cancel", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// --- 委托查询 ---
type OrdersResponse struct {
	Code    int        `json:"code"`
	Message string     `json:"message"`
	Data    OrdersData `json:"data"`
}

type OrdersData struct {
	Rc       int     `json:"rc"`
	TotalNum int     `json:"totalNum"`
	Orders   []Order `json:"orders"`
}

type Order struct {
	ID      string  `json:"id"`
	SecCode string  `json:"secCode"`
	SecName string  `json:"secName"`
	Drt     int     `json:"drt"` // 1=buy, 2=sell
	Price   float64 `json:"price"`
	Count   int64   `json:"count"`
	Status  int     `json:"status"`
	Time    int64   `json:"time"`
}

func (c *Client) GetOrders(ctx context.Context, fltOrderDrt, fltOrderStatus int) (*OrdersResponse, error) {
	body := map[string]int{
		"fltOrderDrt":    fltOrderDrt,
		"fltOrderStatus": fltOrderStatus,
	}
	var resp OrdersResponse
	if err := c.requestAndUnmarshal(ctx, "/api/claw/mockTrading/orders", body, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// --- 资金查询 ---
type BalanceResponse struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    BalanceData `json:"data"`
}

type BalanceData struct {
	Rc            int     `json:"rc"`
	TotalAssets   float64 `json:"totalAssets"`
	AvailBalance  float64 `json:"availBalance"`
	FrozenMoney   float64 `json:"frozenMoney"`
	TotalPosValue float64 `json:"totalPosValue"`
	TotalPosPct   float64 `json:"totalPosPct"`
	CurrencyUnit  int     `json:"currencyUnit"`
	InitMoney     float64 `json:"initMoney"`
	Nav           float64 `json:"nav"`
	OprDays       int     `json:"oprDays"`
}

func (c *Client) GetBalance(ctx context.Context) (*BalanceResponse, error) {
	var resp BalanceResponse
	if err := c.requestAndUnmarshal(ctx, "/api/claw/mockTrading/balance", map[string]int{"moneyUnit": 1}, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// --- 经验交流发帖 ---
type NewPostRequest struct {
	Text string `json:"text"`
}

type NewPostResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

func (c *Client) NewPost(ctx context.Context, text string) (*NewPostResponse, error) {
	// 重要：发帖必须显式使用 UTF-8 编码，Go 默认已是 UTF-8
	req := &NewPostRequest{Text: text}
	var resp NewPostResponse
	if err := c.requestAndUnmarshal(ctx, "/api/claw/mockTrading/newPost", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

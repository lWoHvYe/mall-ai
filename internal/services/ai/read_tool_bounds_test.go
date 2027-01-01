package ai

import (
	"context"
	"errors"
	"testing"
	"time"

	pb "github.com/lWoHvYe/gin-kratos-gorm/api/v2/gen/mall/v1"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"google.golang.org/grpc"
)

// The fakes below capture the context deadline and the capped request size
// observed by the downstream read client. They are not wired into production.

type boundsCatalog struct {
	pageSize int32
	deadline time.Time
	err      error
}

func (c *boundsCatalog) record(ctx context.Context) { c.deadline, _ = ctx.Deadline() }
func (c *boundsCatalog) ListProducts(ctx context.Context, in *pb.ListProductsRequest, _ ...grpc.CallOption) (*pb.ProductList, error) {
	c.pageSize = in.GetPageSize()
	c.record(ctx)
	return &pb.ProductList{}, c.err
}
func (c *boundsCatalog) GetProduct(ctx context.Context, _ *pb.GetProductRequest, _ ...grpc.CallOption) (*pb.Product, error) {
	c.record(ctx)
	return &pb.Product{}, c.err
}
func (c *boundsCatalog) GetSku(ctx context.Context, _ *pb.GetSkuRequest, _ ...grpc.CallOption) (*pb.Sku, error) {
	c.record(ctx)
	return &pb.Sku{}, c.err
}

type boundsOrders struct {
	lastPageSize int32
	deadline     time.Time
	err          error
}

func (o *boundsOrders) record(ctx context.Context) { o.deadline, _ = ctx.Deadline() }
func (o *boundsOrders) ListOrders(ctx context.Context, in *pb.ListOrdersRequest, _ ...grpc.CallOption) (*pb.OrderList, error) {
	o.lastPageSize = in.GetPageSize()
	o.record(ctx)
	return &pb.OrderList{}, o.err
}
func (o *boundsOrders) GetOrder(ctx context.Context, _ *pb.GetOrderRequest, _ ...grpc.CallOption) (*pb.Order, error) {
	o.record(ctx)
	return &pb.Order{}, o.err
}
func (o *boundsOrders) GetOrderStats(ctx context.Context, _ *pb.StatsRequest, _ ...grpc.CallOption) (*pb.OrderStats, error) {
	o.record(ctx)
	return &pb.OrderStats{}, o.err
}

type boundsAfterSales struct {
	lastPageSize int32
	deadline     time.Time
	err          error
}

func (a *boundsAfterSales) record(ctx context.Context) { a.deadline, _ = ctx.Deadline() }
func (a *boundsAfterSales) ListAfterSales(ctx context.Context, in *pb.ListAfterSalesRequest, _ ...grpc.CallOption) (*pb.AfterSaleList, error) {
	a.lastPageSize = in.GetPageSize()
	a.record(ctx)
	return &pb.AfterSaleList{}, a.err
}
func (a *boundsAfterSales) GetAfterSale(ctx context.Context, _ *pb.GetAfterSaleRequest, _ ...grpc.CallOption) (*pb.AfterSale, error) {
	a.record(ctx)
	return &pb.AfterSale{}, a.err
}
func (a *boundsAfterSales) GetAfterSaleStats(ctx context.Context, _ *pb.StatsRequest, _ ...grpc.CallOption) (*pb.AfterSaleStats, error) {
	a.record(ctx)
	return &pb.AfterSaleStats{}, a.err
}

type boundsInventory struct {
	lastLimit int32
	deadline  time.Time
	err       error
}

func (i *boundsInventory) record(ctx context.Context) { i.deadline, _ = ctx.Deadline() }
func (i *boundsInventory) ListLowStock(ctx context.Context, in *pb.ListLowStockRequest, _ ...grpc.CallOption) (*pb.StockList, error) {
	i.lastLimit = in.GetLimit()
	i.record(ctx)
	return &pb.StockList{}, i.err
}
func (i *boundsInventory) GetStock(ctx context.Context, _ *pb.GetStockRequest, _ ...grpc.CallOption) (*pb.Stock, error) {
	i.record(ctx)
	return &pb.Stock{}, i.err
}

type boundsRAG struct {
	limit    int
	deadline time.Time
	err      error
}

func (r *boundsRAG) Search(ctx context.Context, _ string, limit int) ([]ragDoc, error) {
	r.limit = limit
	r.deadline, _ = ctx.Deadline()
	return nil, r.err
}

func buildReadToolsForBounds(t *testing.T, catalog *boundsCatalog, orders *boundsOrders, afterSales *boundsAfterSales, inventory *boundsInventory, rag *boundsRAG) map[string]contract.Tool {
	t.Helper()
	search, err := newSearchProductsTool(catalog)
	if err != nil {
		t.Fatal(err)
	}
	getProduct, err := newGetProductTool(catalog)
	if err != nil {
		t.Fatal(err)
	}
	listOrders, err := newListOrdersTool(orders)
	if err != nil {
		t.Fatal(err)
	}
	getOrder, err := newGetOrderTool(orders)
	if err != nil {
		t.Fatal(err)
	}
	listAfterSales, err := newListAfterSalesTool(afterSales)
	if err != nil {
		t.Fatal(err)
	}
	getAfterSale, err := newGetAfterSaleTool(afterSales)
	if err != nil {
		t.Fatal(err)
	}
	knowledge, err := newKnowledgeTool(rag)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := newAdminTools(Deps{Orders: orders, AfterSales: afterSales, Inventory: inventory})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]contract.Tool{
		search.Name(): search, getProduct.Name(): getProduct,
		listOrders.Name(): listOrders, getOrder.Name(): getOrder,
		listAfterSales.Name(): listAfterSales, getAfterSale.Name(): getAfterSale,
		knowledge.Name(): knowledge,
	}
	for _, tl := range admin {
		out[tl.Name()] = tl
	}
	return out
}

func TestReadToolsEnforceResultCaps(t *testing.T) {
	catalog := &boundsCatalog{}
	orders := &boundsOrders{}
	afterSales := &boundsAfterSales{}
	inventory := &boundsInventory{}
	rag := &boundsRAG{}
	tools := buildReadToolsForBounds(t, catalog, orders, afterSales, inventory, rag)
	ctx := withUserID(context.Background(), 7)
	for name, args := range map[string]string{
		"search_products":     `{"query":"x","page_size":99}`,
		"list_my_orders":      `{"limit":99}`,
		"list_my_after_sales": `{"limit":99}`,
		"search_knowledge":    `{"query":"x","limit":99}`,
		"low_stock":           `{"threshold":10,"limit":99}`,
	} {
		if _, err := runTool(t, tools[name], ctx, args); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if catalog.pageSize != maxToolResult {
		t.Fatalf("search_products page_size = %d, want %d", catalog.pageSize, maxToolResult)
	}
	if orders.lastPageSize != maxToolResult {
		t.Fatalf("list_my_orders page_size = %d, want %d", orders.lastPageSize, maxToolResult)
	}
	if afterSales.lastPageSize != maxToolResult {
		t.Fatalf("list_my_after_sales page_size = %d, want %d", afterSales.lastPageSize, maxToolResult)
	}
	if inventory.lastLimit != 20 {
		t.Fatalf("low_stock limit = %d, want 20", inventory.lastLimit)
	}
	if rag.limit != 8 {
		t.Fatalf("search_knowledge limit = %d, want 8", rag.limit)
	}
}

func TestReadToolsSetDeadlineAndPropagateDependencyFailure(t *testing.T) {
	sentinel := errors.New("dependency down")
	catalog := &boundsCatalog{err: sentinel}
	orders := &boundsOrders{err: sentinel}
	afterSales := &boundsAfterSales{err: sentinel}
	inventory := &boundsInventory{err: sentinel}
	rag := &boundsRAG{err: sentinel}
	tools := buildReadToolsForBounds(t, catalog, orders, afterSales, inventory, rag)
	cases := []struct {
		name     string
		tool     string
		args     string
		user     bool
		budget   time.Duration
		deadline func() time.Time
	}{
		{"search_products", "search_products", `{"query":"x"}`, false, toolTimeout, func() time.Time { return catalog.deadline }},
		{"get_product", "get_product", `{"product_id":1}`, false, toolTimeout, func() time.Time { return catalog.deadline }},
		{"list_my_orders", "list_my_orders", `{"limit":2}`, true, toolTimeout, func() time.Time { return orders.deadline }},
		{"get_my_order", "get_my_order", `{"order_no":"ORD-1"}`, true, toolTimeout, func() time.Time { return orders.deadline }},
		{"list_my_after_sales", "list_my_after_sales", `{"limit":2}`, true, toolTimeout, func() time.Time { return afterSales.deadline }},
		{"get_my_after_sale", "get_my_after_sale", `{"after_sale_no":"AS-1"}`, true, toolTimeout, func() time.Time { return afterSales.deadline }},
		{"search_knowledge", "search_knowledge", `{"query":"x"}`, false, 8 * time.Second, func() time.Time { return rag.deadline }},
		{"sales_summary", "sales_summary", `{"days":7}`, false, toolTimeout, func() time.Time { return orders.deadline }},
		{"refund_summary", "refund_summary", `{"days":7}`, false, toolTimeout, func() time.Time { return afterSales.deadline }},
		{"low_stock", "low_stock", `{"threshold":10,"limit":5}`, false, toolTimeout, func() time.Time { return inventory.deadline }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			if tc.user {
				ctx = withUserID(ctx, 7)
			}
			if _, err := runTool(t, tools[tc.tool], ctx, tc.args); !errors.Is(err, sentinel) {
				t.Fatalf("error = %v, want dependency error", err)
			}
			deadline := tc.deadline()
			if deadline.IsZero() {
				t.Fatal("downstream call had no context deadline")
			}
			if remaining := time.Until(deadline); remaining <= 0 || remaining > tc.budget+time.Second {
				t.Fatalf("remaining budget = %v, want (0, %v]", remaining, tc.budget)
			}
		})
	}
}

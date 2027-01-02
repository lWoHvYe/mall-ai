package ai

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	pb "github.com/lWoHvYe/gin-kratos-gorm/api/v2/gen/mall/v1"
	goredis "github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// SPEC-0048 T006 debt-closure tests (§9 #1/#2/#4). Classification (no fake
// reds, 0046 discipline): reconcile/swap/fault exercise EXISTING behavior and
// are written to PASS (gap closure = missing evidence, not missing code);
// recycle family is the genuinely-red NEW behavior (rag_recycle_test.go).

func TestRAGReconcileDirect(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR required")
	}
	ctx := context.Background()
	client := newTestRedisClient(addr)
	defer func() { _ = client.Close() }()
	base := "ai_kb_rec_" + fmt.Sprint(time.Now().UnixNano())
	cat := &driftCatalog{products: []*pb.Product{
		{Id: 901, Name: "甲商品", Status: "ON_SALE", MinPriceCent: 100},
		{Id: 902, Name: "乙商品", Status: "ON_SALE", MinPriceCent: 200},
	}}
	rag, err := OpenRAG(ctx, RAGConfig{Provider: "hash", Dim: 64, Index: base}, cat, client, testLogger())
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	t.Cleanup(func() { cleanupRAGBase(ctx, client, base) })

	// drift: product added + one indexed-but-gone orphan key
	cat.products = append(cat.products, &pb.Product{Id: 903, Name: "丙商品", Status: "ON_SALE", MinPriceCent: 300})
	if err := client.HSet(ctx, rag.prefix+"product:999", "kind", "product", "title", "幽灵").Err(); err != nil {
		t.Fatal(err)
	}
	if err := rag.ReconcileProducts(ctx, cat); err != nil {
		t.Fatal(err)
	}
	if _, err := client.HGet(ctx, rag.prefix+"product:903", "title").Result(); err != nil {
		t.Fatalf("added product not reconciled in: %v", err)
	}
	if _, err := client.HGet(ctx, rag.prefix+"product:999", "title").Result(); !errors.Is(err, goredis.Nil) {
		t.Fatalf("orphan not removed: %v", err)
	}
	// idempotence: second pass changes nothing (content hash skip + no re-delete)
	before := searchTop(t, ctx, rag, "丙商品")
	if err := rag.ReconcileProducts(ctx, cat); err != nil {
		t.Fatal(err)
	}
	if after := searchTop(t, ctx, rag, "丙商品"); after != before {
		t.Fatalf("reconcile unstable: %s vs %s", before, after)
	}
}

func TestRAGFollowerSwapAtomic(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR required")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := newTestRedisClient(addr)
	defer func() { _ = client.Close() }()
	base := "ai_kb_sw_" + fmt.Sprint(time.Now().UnixNano())
	t.Cleanup(func() { cleanupRAGBase(ctx, client, base) })

	// v1 published
	rag1, err := OpenRAG(ctx, RAGConfig{Provider: "hash", Dim: 64, Index: base},
		&driftCatalog{products: []*pb.Product{{Id: 801, Name: "旧款手机", Status: "ON_SALE", MinPriceCent: 100}}}, client, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	lazy := NewLazyRAG()
	var swaps atomic.Int64
	var current atomic.Value
	current.Store(rag1)
	lazy.Set(rag1)

	done := make(chan struct{})
	go func() {
		RunRAGFollower(ctx, RAGConfig{Provider: "hash", Dim: 64, Index: base}, client, testLogger(), 50*time.Millisecond,
			func(r RAGIndex) {
				current.Store(r)
				lazy.Set(r)
				swaps.Add(1)
			})
		close(done)
	}()

	// v2 published afterwards (pointer moves; follower must swap exactly once)
	rag2, err := OpenRAG(ctx, RAGConfig{Provider: "hash", Dim: 64, Index: base},
		&driftCatalog{products: []*pb.Product{{Id: 802, Name: "新款音箱", Status: "ON_SALE", MinPriceCent: 200}}}, client, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	_ = rag2 // publishing v2 is the trigger; instance itself unused
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if swaps.Load() >= 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if swaps.Load() < 1 {
		t.Fatal("follower never swapped to the new version")
	}
	// atomicity: reads keep succeeding during/after swap and eventually see v2 content
	var sawNew bool
	for i := 0; i < 40; i++ {
		docs, err := lazy.Search(ctx, "新款音箱", 3)
		if err != nil {
			t.Fatalf("read during/after swap failed (must stay available): %v", err)
		}
		for _, d := range docs {
			if strings.Contains(d.Title, "新款") {
				sawNew = true
			}
		}
		if sawNew {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !sawNew {
		t.Fatal("never observed new version content after swap")
	}
	cancel()
	<-done
}

func TestRAGFaultInjectionEmbedFailure(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR required")
	}
	ctx := context.Background()
	client := newTestRedisClient(addr)
	defer func() { _ = client.Close() }()
	base := "ai_kb_fl_" + fmt.Sprint(time.Now().UnixNano())
	t.Cleanup(func() { cleanupRAGBase(ctx, client, base) })
	rag, err := OpenRAG(ctx, RAGConfig{Provider: "hash", Dim: 64, Index: base}, &driftCatalog{}, client, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	broken := &redisRAG{client: rag.client, embedder: failEmbedder{}, base: rag.base, index: rag.index, prefix: rag.prefix, log: testLogger()}

	// Search: error classified as embed failure, never a panic, no partial state
	_, err = broken.Search(ctx, "任何东西", 5)
	if err == nil || !strings.Contains(err.Error(), "embed query") {
		t.Fatalf("want embed classification, got %v", err)
	}
	// Upsert: 0 side effects on embed failure
	before := keysOf(ctx, t, client, rag.prefix+"product:910")
	err = broken.UpsertProduct(ctx, &pb.Product{Id: 910, Name: "故障注入商品", Status: "ON_SALE", MinPriceCent: 1})
	if err == nil {
		t.Fatal("upsert must fail with broken embedder")
	}
	if after := keysOf(ctx, t, client, rag.prefix+"product:910"); after != before {
		t.Fatalf("partial write on failure: %d -> %d", before, after)
	}
	// lazy fail-closed preserved (pre-Set errors classified)
	lazy := NewLazyRAG()
	if _, err := lazy.Search(ctx, "x", 3); err == nil {
		t.Fatal("lazy must stay fail-closed before Set")
	}
}

type failEmbedder struct{}

func (failEmbedder) Dim() int { return 8 }
func (failEmbedder) Embed(context.Context, []string) ([][]float32, error) {
	return nil, errors.New("boom")
}

func searchTop(t *testing.T, ctx context.Context, rag *redisRAG, q string) string {
	t.Helper()
	docs, err := rag.Search(ctx, q, 5)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, d := range docs {
		ids = append(ids, d.ID)
	}
	return strings.Join(ids, ",")
}

func keysOf(ctx context.Context, t *testing.T, client *goredis.Client, key string) int {
	t.Helper()
	n, err := client.Exists(ctx, key).Result()
	if err != nil {
		t.Fatal(err)
	}
	return int(n)
}

func cleanupRAGBase(ctx context.Context, client *goredis.Client, base string) {
	names, _ := client.Do(ctx, "FT._LIST").StringSlice()
	for _, n := range names {
		if strings.HasPrefix(n, base) {
			_ = client.Do(ctx, "FT.DROPINDEX", n).Err()
		}
	}
	keys, _ := client.Keys(ctx, base+"*").Result()
	if len(keys) > 0 {
		_ = client.Del(ctx, keys...).Err()
	}
	members, _ := client.SMembers(ctx, "ai:rag:versions").Result()
	for _, m := range members {
		if strings.Contains(m, base) {
			_ = client.SRem(ctx, "ai:rag:versions", m).Err()
		}
	}
	_ = client.Del(ctx, base+":retired").Err()
}

func goredisNil() error { return goredis.Nil }

// driftCatalog: mutable catalogClient for reconcile/fault tests.
type driftCatalog struct {
	products []*pb.Product
}

func (d *driftCatalog) ListProducts(_ context.Context, in *pb.ListProductsRequest, _ ...grpc.CallOption) (*pb.ProductList, error) {
	return &pb.ProductList{Total: int64(len(d.products)), Products: d.products}, nil
}

func (d *driftCatalog) GetProduct(_ context.Context, in *pb.GetProductRequest, _ ...grpc.CallOption) (*pb.Product, error) {
	for _, p := range d.products {
		if p.GetId() == in.GetId() {
			return p, nil
		}
	}
	return nil, status.Error(codes.NotFound, "gone")
}

func (d *driftCatalog) GetSku(_ context.Context, _ *pb.GetSkuRequest, _ ...grpc.CallOption) (*pb.Sku, error) {
	return &pb.Sku{}, nil
}

package bloblang_test

import (
	"fmt"
	"testing"

	"github.com/gosolu/bloblang"
)

func BenchmarkParse(b *testing.B) {
	env := bloblang.NewEnvironment()

	cases := []struct {
		name    string
		mapping string
	}{
		{
			name: "Simple",
			mapping: `
root.foo = this.foo.uppercase()
root.bar = this.bar.lowercase()
root.baz = this.baz.slice(0, 10)
`,
		},
		{
			name: "Complex",
			mapping: `
map normalize_item {
  root.id = this.id.string()
  root.name = this.name.trim().lowercase()
  root.price = this.price * 1.1
  root.in_stock = this.qty > 0
}

let discount = if this.vip == true { 0.2 } else { 0.0 }
root.order_id = this.id
root.customer.name = this.customer.first + " " + this.customer.last
root.customer.tier = match this.customer.points {
  this >= 1000 => "gold"
  this >= 500 => "silver"
  _ => "bronze"
}
root.items = this.items.filter(item -> item.qty > 0).map_each(item -> item.apply("normalize_item"))
root.total = this.items.fold(0.0, item -> item.tally + (item.value.price * item.value.qty)) * (1.0 - $discount)
root.tags = this.tags.map_each(t -> t.lowercase()).sort()
`,
		},
		{
			name:    "SingleExpr",
			mapping: `this.a.b.c + this.d * 2`,
		},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_, err := env.Parse(tc.mapping)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkQuerySimpleFields(b *testing.B) {
	env := bloblang.NewEnvironment()
	exec, err := env.Parse(`
root.id = this.id
root.name = this.user.name
root.email = this.user.email
root.active = this.user.active
root.score = this.metrics.score
`)
	if err != nil {
		b.Fatal(err)
	}

	input := map[string]any{
		"id": "usr_123456",
		"user": map[string]any{
			"name":   "Alice Smith",
			"email":  "alice@example.com",
			"active": true,
		},
		"metrics": map[string]any{
			"score": 98.5,
		},
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := exec.Query(input); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkQueryNestedAssign(b *testing.B) {
	env := bloblang.NewEnvironment()
	exec, err := env.Parse(`
root.a.b.c = this.x
root.a.b.d = this.y
root.a.e.f.g = this.z
root.meta.version = 1
root.meta.source = "bench"
`)
	if err != nil {
		b.Fatal(err)
	}

	input := map[string]any{
		"x": "hello",
		"y": int64(42),
		"z": true,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := exec.Query(input); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkQueryArithmeticAndControlFlow(b *testing.B) {
	env := bloblang.NewEnvironment()
	exec, err := env.Parse(`
let subtotal = this.price * this.qty + this.shipping
let rate = if this.tier == "gold" {
  0.15
} else if this.tier == "silver" {
  0.10
} else {
  0.0
}
root.total = $subtotal * (1.0 - $rate)
root.bucket = match {
  $subtotal >= 1000 => "large"
  $subtotal >= 100 => "medium"
  _ => "small"
}
root.is_eligible = this.active && this.qty > 0 && $subtotal > 50
`)
	if err != nil {
		b.Fatal(err)
	}

	input := map[string]any{
		"price":    24.99,
		"qty":      int64(5),
		"shipping": 9.95,
		"tier":     "silver",
		"active":   true,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := exec.Query(input); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkQueryArrayOps(b *testing.B) {
	env := bloblang.NewEnvironment()

	nums := make([]any, 100)
	objs := make([]any, 100)
	for i := range nums {
		nums[i] = int64(i)
		objs[i] = map[string]any{
			"id":    fmt.Sprintf("item-%03d", (i*37)%100),
			"score": int64((i * 17) % 100),
			"tag":   "active",
		}
	}
	input := map[string]any{
		"nums": nums,
		"objs": objs,
	}

	cases := []struct {
		name    string
		mapping string
	}{
		{
			name:    "MapEachNums",
			mapping: `root.out = this.nums.map_each(n -> n * 2 + 1)`,
		},
		{
			name:    "FilterNums",
			mapping: `root.out = this.nums.filter(n -> n >= 50)`,
		},
		{
			name:    "FoldNums",
			mapping: `root.out = this.nums.fold(0, item -> item.tally + item.value)`,
		},
		{
			name:    "AllNums",
			mapping: `root.out = this.nums.all(n -> n >= 0)`,
		},
		{
			name:    "SortByObjs",
			mapping: `root.out = this.objs.sort_by(o -> o.score)`,
		},
		{
			name:    "FilterMapObjs",
			mapping: `root.out = this.objs.filter(o -> o.score >= 50).map_each(o -> o.id)`,
		},
	}

	for _, tc := range cases {
		exec, err := env.Parse(tc.mapping)
		if err != nil {
			b.Fatal(err)
		}
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := exec.Query(input); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkQueryObjectOps(b *testing.B) {
	env := bloblang.NewEnvironment()

	objA := map[string]any{}
	objB := map[string]any{}
	nested := map[string]any{}
	for i := 0; i < 20; i++ {
		k := fmt.Sprintf("key_%02d", i)
		objA[k] = fmt.Sprintf("val_a_%02d", i)
		if i%2 == 0 {
			objB[k] = fmt.Sprintf("val_b_%02d", i)
		} else {
			objB[fmt.Sprintf("extra_%02d", i)] = int64(i)
		}
		nested[k] = map[string]any{
			"name":  k,
			"count": int64(i),
			"tags":  []any{"a", "b"},
		}
	}
	input := map[string]any{
		"a":      objA,
		"b":      objB,
		"nested": nested,
	}

	cases := []struct {
		name    string
		mapping string
	}{
		{
			name:    "Merge",
			mapping: `root = this.a.merge(this.b)`,
		},
		{
			name:    "Assign",
			mapping: `root = this.a.assign(this.b)`,
		},
		{
			name:    "Collapse",
			mapping: `root = this.nested.collapse()`,
		},
		{
			name:    "MapEachObj",
			mapping: `root = this.a.map_each(item -> item.value.uppercase())`,
		},
		{
			name:    "FilterObj",
			mapping: `root = this.a.filter(item -> item.key.contains("0"))`,
		},
	}

	for _, tc := range cases {
		exec, err := env.Parse(tc.mapping)
		if err != nil {
			b.Fatal(err)
		}
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := exec.Query(input); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkQueryStringsAndTime(b *testing.B) {
	env := bloblang.NewEnvironment()

	cases := []struct {
		name    string
		mapping string
		input   any
	}{
		{
			name: "StringOps",
			mapping: `
root.upper = this.msg.uppercase()
root.lower = this.msg.lowercase()
root.parts = this.csv.split(",")
root.replaced = this.msg.replace_all("world", "bloblang")
root.has = this.msg.contains("world")
`,
			input: map[string]any{
				"msg": "Hello, world! Welcome to the world of data.",
				"csv": "alpha,beta,gamma,delta,epsilon",
			},
		},
		{
			name:    "Strftime",
			mapping: `root.formatted = this.ts.ts_parse("2006-01-02T15:04:05Z07:00").ts_strftime("%Y-%m-%d %H:%M:%S %z")`,
			input:   map[string]any{"ts": "2025-03-15T14:30:45Z"},
		},
		{
			name:    "Strptime",
			mapping: `root.unix = this.ts.ts_strptime("%Y-%m-%d %H:%M:%S %z").ts_unix()`,
			input:   map[string]any{"ts": "2025-03-15 14:30:45 +0000"},
		},
	}

	for _, tc := range cases {
		exec, err := env.Parse(tc.mapping)
		if err != nil {
			b.Fatal(err)
		}
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := exec.Query(tc.input); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkQueryMapApply(b *testing.B) {
	env := bloblang.NewEnvironment()
	exec, err := env.Parse(`
map transform {
  root.id = this.id
  root.label = this.name.uppercase()
  root.double = this.val * 2
}

root.items = this.items.map_each(item -> item.apply("transform"))
`)
	if err != nil {
		b.Fatal(err)
	}

	items := make([]any, 50)
	for i := range items {
		items[i] = map[string]any{
			"id":   int64(i),
			"name": "widget",
			"val":  int64(i + 1),
		}
	}
	input := map[string]any{"items": items}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := exec.Query(input); err != nil {
			b.Fatal(err)
		}
	}
}

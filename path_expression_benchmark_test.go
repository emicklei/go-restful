package restful

import (
	"fmt"
	"sync"
	"testing"
)

func BenchmarkNewPathExpression_DistinctKubernetesRoutes(b *testing.B) {
	paths := make([]string, 870)
	for i := range paths {
		paths[i] = fmt.Sprintf("/api/group-%d/v1/namespaces/{namespace}/resource-%d/{name}", i%40, i)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		regexpCache = sync.Map{}
		for _, path := range paths {
			if _, err := newPathExpression(path); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func BenchmarkPathMatcherHot(b *testing.B) {
	p, err := newPathExpression("/bench-606/namespaces/{ns}/resources/{name}")
	if err != nil {
		b.Fatal(err)
	}
	const req = "/bench-606/namespaces/default/resources/example"
	if len(p.Matcher.FindStringSubmatch(req)) == 0 {
		b.Fatal("fixture did not match")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(p.Matcher.FindStringSubmatch(req)) == 0 {
			b.Fatal("fixture did not match")
		}
	}
}

func BenchmarkPathMatcherRegisterAndFirstMatch(b *testing.B) {
	const path = "/bench-606/cold/namespaces/{ns}/resources/{name}"
	const req = "/bench-606/cold/namespaces/default/resources/example"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		regexpCache = sync.Map{}
		p, err := newPathExpression(path)
		if err != nil {
			b.Fatal(err)
		}
		if len(p.Matcher.FindStringSubmatch(req)) == 0 {
			b.Fatal("fixture did not match")
		}
	}
}

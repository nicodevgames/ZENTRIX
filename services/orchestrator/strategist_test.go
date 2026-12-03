package main

import (
	"errors"
	"strings"
	"testing"
)

func country(k string, spendUSD float64, clicks int64, conv float64) MarketRow {
	return MarketRow{Dimension: "country", Key: k, Impressions: 10000, Clicks: clicks, SpendMicros: int64(spendUSD * 1e6), Conversions: conv}
}

func TestPickMarketCuts(t *testing.T) {
	// PE gasta 20 USD sin un solo clic: fuera. CO cuesta 1 USD/clic frente a 0,2 de MX: fuera.
	rows := []MarketRow{country("MX", 20, 100, 0), country("CO", 20, 20, 0), country("PE", 20, 0, 0)}
	cuts := PickMarketCuts(rows, []string{"MX", "CO", "PE"}, 5_000_000)
	if len(cuts) != 2 || cuts["PE"] == "" || cuts["CO"] == "" {
		t.Fatalf("cortes inesperados: %v", cuts)
	}
	// Poco gasto: todavía no se juzga.
	if c := PickMarketCuts([]MarketRow{country("MX", 2, 10, 0), country("PE", 2, 0, 0)}, []string{"MX", "PE"}, 5_000_000); len(c) != 0 {
		t.Fatalf("no debía cortar con poco gasto: %v", c)
	}
	// Sin ningún resultado no se decide nada (y nunca se quitan todos).
	if c := PickMarketCuts([]MarketRow{country("MX", 30, 0, 0), country("PE", 30, 0, 0)}, []string{"MX", "PE"}, 5_000_000); len(c) != 0 {
		t.Fatalf("no debía cortar sin resultados: %v", c)
	}
	// Con conversiones se juzga por conversiones, no por clics.
	rows = []MarketRow{country("MX", 30, 10, 6), country("CO", 30, 300, 0)}
	if c := PickMarketCuts(rows, []string{"MX", "CO"}, 5_000_000); c["CO"] == "" || c["MX"] != "" {
		t.Fatalf("debía cortar CO por conversiones: %v", c)
	}
	// Un solo país: nunca se toca.
	if c := PickMarketCuts([]MarketRow{country("MX", 50, 0, 0)}, []string{"MX"}, 5_000_000); len(c) != 0 {
		t.Fatalf("no debía tocar un solo país: %v", c)
	}
}

func TestBudgetDecision(t *testing.T) {
	// 7 días gastando 70 USD con 100 resultados (0,70 c/u) y objetivo 1 USD: sube 20 % hasta el tope.
	if n, why := BudgetDecision(70e6, 100, 1000, 1, 50); n != 1200 || why == "" {
		t.Fatalf("debía subir a 1200: %d %q", n, why)
	}
	if n, _ := BudgetDecision(70e6, 100, 1000, 1, 11); n != 1100 {
		t.Fatalf("debía respetar el tope: %d", n)
	}
	// Costo por resultado 2 USD con objetivo 1: baja 20 %.
	if n, _ := BudgetDecision(70e6, 35, 1000, 1, 50); n != 800 {
		t.Fatalf("debía bajar a 800: %d", n)
	}
	// Sin datos suficientes (menos de 2 días de presupuesto gastado): no cambia.
	if n, _ := BudgetDecision(15e6, 1, 1000, 1, 50); n != 1000 {
		t.Fatalf("no debía cambiar: %d", n)
	}
	// Nunca por debajo de 1,00.
	if n, _ := BudgetDecision(70e6, 0, 110, 1, 50); n != 100 {
		t.Fatalf("mínimo 100: %d", n)
	}
}

func TestStrategyValidate(t *testing.T) {
	s := StrategyConfig{AutoBudget: true}
	if s.Validate() == nil {
		t.Fatal("presupuesto automático sin objetivo ni tope debía fallar")
	}
	s = StrategyConfig{Remarketing: true, RemarketingPct: 500}
	s.Validate()
	if s.RemarketingPct != 60 || s.RemarketingAfterDays != 3 {
		t.Fatalf("límites no aplicados: %+v", s)
	}
}

func TestResearchBrief(t *testing.T) {
	out := researchBrief([]byte(`{"summary":"Mercado en crecimiento","audience":["Operadores nuevos"],
		"angles":[{"angle":"Lanza en 7 días","why":"rapidez","hook":"¿Tu casino en una semana?","headline":"Tu casino en 7 días"}],
		"competitors":[{"name":"X","weaknesses":["soporte lento"]}],"avoid":["promesas de ganancias"]}`))
	for _, want := range []string{"Mercado en crecimiento", "Lanza en 7 días", "soporte lento", "promesas de ganancias"} {
		if !strings.Contains(out, want) {
			t.Fatalf("falta %q en %q", want, out)
		}
	}
	if researchBrief([]byte(`{}`)) != "" {
		t.Fatal("vacío debía dar cadena vacía")
	}
}

func TestBriefText(t *testing.T) {
	cases := map[string]string{
		`"texto"`: "texto", `{"brief":"hola"}`: "hola", `{"brief":{"brief":"anidado"},"nota":"x"}`: "anidado",
	}
	for in, want := range cases {
		if got := briefText([]byte(in)); got != want {
			t.Fatalf("%s: %q != %q", in, got, want)
		}
	}
	if got := serviceErr(errors.New("http://x:8082/v1/research -> HTTP 400: falta la clave")); got != "falta la clave" {
		t.Fatal(got)
	}
}

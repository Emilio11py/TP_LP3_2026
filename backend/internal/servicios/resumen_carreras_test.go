// Archivo resumen_carreras_test.go
// AÑADIDO PARA EXAMEN FINAL 1
// Prueba los cálculos agregados sin alterar las reglas de progreso.
package servicios

import "testing"

func TestCalcularResumenCarreraTruncaPromedioYPorcentaje(t *testing.T) {
	resumen := calcularResumenCarrera("Informática", []int{20, 15, 0})
	if resumen.TotalAlumnos != 3 || resumen.PromedioCAE != 11.6 ||
		resumen.Completaron != 1 || resumen.PorcentajeCumplimiento != 33.3 {
		t.Fatalf("resumen = %+v", resumen)
	}
}

func TestConstruirTotalesSinAlumnos(t *testing.T) {
	resumen := construirTotales(0, 0, 0)
	if resumen.PromedioCAE != 0 || resumen.PorcentajeCumplimiento != 0 ||
		resumen.TotalAlumnos != 0 {
		t.Fatalf("totales vacíos = %+v", resumen)
	}
}

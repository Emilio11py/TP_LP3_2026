// Archivo calculadora_test.go
// Archivo del Sistema CAE.
package servicios

import (
	"math"
	"testing"
)

func TestCalcularCreditosPorActividad(t *testing.T) {
	casos := []struct {
		nombre string
		id     int
		datos  DatosCalculo
		want   float64
	}{
		{"electiva", 1, DatosCalculo{Semanas: 12, HorasSemanales: 3.4}, 3.4},
		{"curso trunca decimales", 2, DatosCalculo{Horas: 25}, 1.5},
		{"curso de 16 horas", 2, DatosCalculo{Horas: 16}, 1},
		{"conferencia FCYT", 3, DatosCalculo{Horas: 32, Organizador: "FCYT"}, 2},
		{"conferencia otra facultad", 3, DatosCalculo{Horas: 32, Organizador: "UC_OTRAS"}, 1},
		{"conferencia externa", 3, DatosCalculo{Horas: 48, Organizador: "EXTERNO"}, 1},
		{"conferencia externa de 4,8 horas", 3, DatosCalculo{Horas: 4.8, Organizador: "EXTERNO"}, 0.1},
		{"conferencia externa de 9,6 horas", 3, DatosCalculo{Horas: 9.6, Organizador: "EXTERNO"}, 0.2},
		{"conferencia externa de 4,7 horas", 3, DatosCalculo{Horas: 4.7, Organizador: "EXTERNO"}, 0},
		{"ayudantia", 4, DatosCalculo{Semanas: 10, HorasSemanales: 4}, 4},
		{"pasantia trunca decimales", 5, DatosCalculo{Horas: 100}, 2},
		{"investigacion limita por trabajo", 6, DatosCalculo{Horas: 320}, 4},
		{"extension", 7, DatosCalculo{Horas: 80}, 2.5},
		{"compromiso social", 8, DatosCalculo{Horas: 64}, 2},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			got, err := CalcularCreditos(caso.id, caso.datos)
			if err != nil {
				t.Fatalf("CalcularCreditos() error = %v", err)
			}
			if got != caso.want {
				t.Errorf("CalcularCreditos() = %v, want %v", got, caso.want)
			}
		})
	}
}

func TestCalcularCreditosRechazaDatosInvalidos(t *testing.T) {
	casos := []struct {
		nombre string
		id     int
		datos  DatosCalculo
	}{
		{"actividad fuera de rango", 9, DatosCalculo{Horas: 16}},
		{"horas ausentes", 2, DatosCalculo{}},
		{"horas no finitas", 2, DatosCalculo{Horas: math.Inf(1)}},
		{"organizador ausente", 3, DatosCalculo{Horas: 16}},
		{"semanas ausentes", 1, DatosCalculo{HorasSemanales: 2}},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			if _, err := CalcularCreditos(caso.id, caso.datos); err == nil {
				t.Fatal("CalcularCreditos() esperaba un error")
			}
		})
	}
}

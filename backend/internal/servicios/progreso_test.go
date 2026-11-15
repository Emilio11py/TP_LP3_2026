// Archivo progreso_test.go
// Archivo del Sistema CAE.
package servicios

import "testing"

func TestCalcularProgresoCuentaSolicitudesYUsaCreditosReconocidos(t *testing.T) {
	calculados := 2.5
	reconocidos := 1.5
	pendientes := 0.8
	progreso, err := CalcularProgreso(ReglasDeActividades(), []FilaProgreso{
		{IDActividad: 2, Estado: " PENDIENTE ", CreditosCalculados: &pendientes},
		{IDActividad: 2, Estado: "EN_REVISION", CreditosCalculados: &calculados},
		{IDActividad: 2, Estado: "APROBADO", CreditosCalculados: &calculados, CreditosReconocidos: &reconocidos},
		{IDActividad: 3, Estado: "RECHAZADO", CreditosCalculados: &pendientes},
	})
	if err != nil {
		t.Fatal(err)
	}
	if progreso.Solicitudes.Pendientes != 1 || progreso.Solicitudes.EnRevision != 1 ||
		progreso.Solicitudes.Aprobadas != 1 || progreso.Solicitudes.Rechazadas != 1 ||
		progreso.Solicitudes.Total != 4 {
		t.Fatalf("conteo de solicitudes = %+v", progreso.Solicitudes)
	}
	if progreso.PorActividad[1].Aprobado != 1.5 ||
		progreso.PorActividad[1].Pendiente != 3.3 {
		t.Fatalf("créditos de cursos = %+v", progreso.PorActividad[1])
	}
}

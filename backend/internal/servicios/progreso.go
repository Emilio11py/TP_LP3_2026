// Archivo progreso.go
// Resume el progreso por actividad sin repetir consultas a la base.
package servicios

import (
	"fmt"
	"math"
	"strings"

	"sistema-cae/internal/modelos"
)

// FilaProgreso contiene los datos de una solicitud ya leída desde SQLite.
type FilaProgreso struct {
	IDActividad         int
	Estado              string
	CreditosCalculados  *float64
	CreditosReconocidos *float64
	CargaHorariaMinutos int
	Organizador         string
	Semanas             int
	HorasSemanales      float64
}

// CalcularProgreso resume solicitudes leídas previamente, sin consultar la base.
func CalcularProgreso(reglas []ReglaActividad, filas []FilaProgreso) (modelos.ProgresoCAE, error) {
	progreso := modelos.ProgresoCAE{
		Meta:         20,
		PorActividad: make([]modelos.ProgresoActividad, len(reglas)),
	}
	indices := make(map[int]int, len(reglas))
	for i, regla := range reglas {
		progreso.PorActividad[i] = modelos.ProgresoActividad{
			IDActividad: regla.IDActividad,
			Nombre:      regla.Nombre,
			Tope:        regla.TopeAcumulado,
		}
		indices[regla.IDActividad] = i
	}

	for _, fila := range filas {
		estado := strings.ToUpper(strings.TrimSpace(fila.Estado))
		progreso.Solicitudes.Total++
		switch estado {
		case "PENDIENTE":
			progreso.Solicitudes.Pendientes++
		case "EN_REVISION":
			progreso.Solicitudes.EnRevision++
		case "APROBADO":
			progreso.Solicitudes.Aprobadas++
		case "RECHAZADO":
			progreso.Solicitudes.Rechazadas++
		}
		indice, existe := indices[fila.IDActividad]
		if !existe {
			continue
		}
		creditos, err := creditoFilaProgreso(fila)
		if err != nil {
			return modelos.ProgresoCAE{}, fmt.Errorf("calcular créditos de actividad %d: %w", fila.IDActividad, err)
		}
		actividad := &progreso.PorActividad[indice]
		actividad.CantidadSolicitudes++
		switch estado {
		case "APROBADO":
			if fila.CreditosReconocidos != nil {
				creditos = *fila.CreditosReconocidos
			}
			actividad.Aprobado += creditos
		case "PENDIENTE", "EN_REVISION":
			actividad.Pendiente += creditos
		case "RECHAZADO":
			progreso.RechazadoEstimado += creditos
		}
	}

	var sumaComputable float64
	for i := range progreso.PorActividad {
		actividad := &progreso.PorActividad[i]
		actividad.Aprobado = math.Round(actividad.Aprobado*10) / 10
		actividad.Pendiente = math.Round(actividad.Pendiente*10) / 10
		actividad.Computable = math.Min(actividad.Aprobado, actividad.Tope)
		sumaComputable += actividad.Computable
		progreso.PendientesEstimado += actividad.Pendiente
	}
	progreso.TotalAprobadoSinTruncar = math.Round(sumaComputable*10) / 10
	progreso.TotalAprobado = int(math.Trunc(progreso.TotalAprobadoSinTruncar))
	progreso.Faltan = math.Max(0, float64(progreso.Meta-progreso.TotalAprobado))
	progreso.Porcentaje = int(math.Min(100, math.Trunc(float64(progreso.TotalAprobado)*100/float64(progreso.Meta))))
	progreso.PendientesEstimado = math.Round(progreso.PendientesEstimado*10) / 10
	progreso.RechazadoEstimado = math.Round(progreso.RechazadoEstimado*10) / 10
	return progreso, nil
}

func creditoFilaProgreso(fila FilaProgreso) (float64, error) {
	if fila.CreditosCalculados != nil {
		return *fila.CreditosCalculados, nil
	}
	horas := float64(fila.CargaHorariaMinutos) / 60
	datos := DatosCalculo{Horas: horas, Organizador: fila.Organizador}
	if fila.IDActividad == 1 || fila.IDActividad == 4 {
		datos.Semanas = fila.Semanas
		datos.HorasSemanales = fila.HorasSemanales
		if datos.Semanas <= 0 {
			datos.Semanas = 1
		}
		if datos.HorasSemanales <= 0 {
			datos.HorasSemanales = horas
		}
	}
	return CalcularCreditos(fila.IDActividad, datos)
}

// Archivo calculadora.go
// Calcula creditos CAE con las reglas de la Resolucion 33/2020 y los topes por actividad.
package servicios

import (
	"fmt"
	"math"
	"strings"
)

// DatosCalculo contiene la información necesaria para calcular una solicitud.
type DatosCalculo struct {
	Horas          float64
	Organizador    string
	Semanas        int
	HorasSemanales float64
}

// ReglaActividad describe la fórmula y los campos requeridos por actividad.
type ReglaActividad struct {
	IDActividad      int                `json:"id_actividad"`
	Nombre           string             `json:"nombre"`
	HorasPorCredito  float64            `json:"horas_por_credito"`
	TopeAcumulado    float64            `json:"tope_acumulado"`
	TopePorSolicitud float64            `json:"tope_por_solicitud,omitempty"`
	CamposRequeridos []string           `json:"campos_requeridos"`
	TasasConferencia map[string]float64 `json:"tasas_conferencia,omitempty"`
}

var reglasActividades = []ReglaActividad{
	{IDActividad: 1, Nombre: "Asignaturas electivas", HorasPorCredito: 1, TopeAcumulado: 5, CamposRequeridos: []string{"materia", "semanas", "horas_semanales"}},
	{IDActividad: 2, Nombre: "Cursos o Talleres", HorasPorCredito: 16, TopeAcumulado: 5, CamposRequeridos: []string{"nombre", "fecha", "horas"}},
	{IDActividad: 3, Nombre: "Conferencias, congresos y seminarios", HorasPorCredito: 16, TopeAcumulado: 4, CamposRequeridos: []string{"nombre", "fecha", "horas", "organizador"}, TasasConferencia: map[string]float64{"FCYT": 16, "UC_OTRAS": 32, "EXTERNO": 48}},
	{IDActividad: 4, Nombre: "Ayudantías", HorasPorCredito: 1, TopeAcumulado: 4, CamposRequeridos: []string{"materia", "semanas", "horas_semanales"}},
	{IDActividad: 5, Nombre: "Pasantías extracurriculares", HorasPorCredito: 48, TopeAcumulado: 4, CamposRequeridos: []string{"nombre", "fecha", "horas"}},
	{IDActividad: 6, Nombre: "Investigación", HorasPorCredito: 32, TopeAcumulado: 8, TopePorSolicitud: 4, CamposRequeridos: []string{"nombre", "fecha", "horas"}},
	{IDActividad: 7, Nombre: "Extensión universitaria", HorasPorCredito: 32, TopeAcumulado: 4, CamposRequeridos: []string{"nombre", "fecha", "horas"}},
	{IDActividad: 8, Nombre: "Compromiso social", HorasPorCredito: 32, TopeAcumulado: 2, CamposRequeridos: []string{"nombre", "fecha", "horas"}},
}

// ReglasDeActividades devuelve una copia de las reglas para su publicación en la API.
func ReglasDeActividades() []ReglaActividad {
	resultado := make([]ReglaActividad, len(reglasActividades))
	for i, regla := range reglasActividades {
		resultado[i] = regla
		resultado[i].CamposRequeridos = append([]string(nil), regla.CamposRequeridos...)
		if regla.TasasConferencia != nil {
			resultado[i].TasasConferencia = make(map[string]float64, len(regla.TasasConferencia))
			for organizador, tasa := range regla.TasasConferencia {
				resultado[i].TasasConferencia[organizador] = tasa
			}
		}
	}
	return resultado
}

// ReglaDeActividad devuelve la configuración de una actividad por ID.
func ReglaDeActividad(id int) (ReglaActividad, bool) {
	for _, regla := range reglasActividades {
		if regla.IDActividad == id {
			return regla, true
		}
	}
	return ReglaActividad{}, false
}

// CalcularCreditos calcula los CAE de una solicitud y los trunca a un decimal.
func CalcularCreditos(idActividad int, datos DatosCalculo) (float64, error) {
	regla, existe := ReglaDeActividad(idActividad)
	if !existe {
		return 0, fmt.Errorf("actividad %d fuera del rango permitido (1 a 8)", idActividad)
	}

	var creditos float64
	if idActividad == 1 || idActividad == 4 {
		if datos.Semanas <= 0 || !esPositivoFinito(datos.HorasSemanales) {
			return 0, fmt.Errorf("semanas y horas semanales deben ser mayores a cero")
		}
		creditos = datos.HorasSemanales
	} else {
		if !esPositivoFinito(datos.Horas) {
			return 0, fmt.Errorf("las horas deben ser mayores a cero")
		}
		tasa := regla.HorasPorCredito
		if idActividad == 3 {
			organizador := strings.ToUpper(strings.TrimSpace(datos.Organizador))
			var existeOrganizador bool
			tasa, existeOrganizador = regla.TasasConferencia[organizador]
			if !existeOrganizador {
				return 0, fmt.Errorf("el organizador de la conferencia es obligatorio y debe ser FCYT, UC_OTRAS o EXTERNO")
			}
		}
		creditos = datos.Horas / tasa
	}

	if regla.TopePorSolicitud > 0 && creditos > regla.TopePorSolicitud {
		creditos = regla.TopePorSolicitud
	}
	return TruncarUnDecimal(creditos), nil
}

// TruncarUnDecimal trunca a un decimal compensando errores de representación flotante.
func TruncarUnDecimal(valor float64) float64 {
	return math.Trunc(valor*10+1e-9) / 10
}

func esPositivoFinito(valor float64) bool {
	return valor > 0 && !math.IsNaN(valor) && !math.IsInf(valor, 0)
}

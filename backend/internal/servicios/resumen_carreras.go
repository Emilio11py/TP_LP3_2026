// Archivo resumen_carreras.go
// AÑADIDO PARA EXAMEN FINAL 1
// Calcula el resumen agregado por carrera sin modificar las reglas de progreso.
package servicios

import (
	"context"
	"database/sql"
	"math"
	"sort"
	"strings"

	"sistema-cae/internal/modelos"
)

// ObtenerResumenCarreras agrupa el progreso existente por carrera activa.
func ObtenerResumenCarreras(ctx context.Context, db *sql.DB, carrera string) (modelos.ResumenCarreras, error) {
	condicion := "u.ACTIVO = 1 AND LOWER(TRIM(u.ROLE_ACCESO)) = 'estudiante'"
	argumentos := make([]interface{}, 0)
	carrera = strings.TrimSpace(carrera)
	if carrera == "Sin carrera" {
		condicion += " AND TRIM(COALESCE(u.CARRERA, '')) = ''"
	} else if carrera != "" {
		condicion += " AND u.CARRERA = ?"
		argumentos = append(argumentos, carrera)
	}

	query := `
		SELECT u.ID_USUARIO, u.CARRERA,
		       s.ID_ACTIVIDAD, COALESCE(s.ESTADO_SOLICITUD, ''),
		       d.CREDITOS_CALCULADOS, d.CREDITOS_RECONOCIDOS,
		       COALESCE(d.CARGA_HORARIA_EN_MINUTOS, 0), COALESCE(d.ORGANIZADOR, ''),
		       COALESCE(d.SEMANAS, 0), COALESCE(d.HORAS_SEMANALES, 0)
		FROM USUARIOS u
		LEFT JOIN SOLICITUDES_CAES s ON s.ID_USUARIO_SOLICITA = u.ID_USUARIO
		LEFT JOIN DETALLE_SOLICITUDES_CAES d ON d.ID_SOLICITUD_CAE = s.ID_SOLICITUD_CAE
		WHERE ` + condicion + `
		ORDER BY u.CARRERA COLLATE NOCASE, u.ID_USUARIO`

	rows, err := db.QueryContext(ctx, query, argumentos...)
	if err != nil {
		return modelos.ResumenCarreras{}, err
	}
	defer rows.Close()

	type datosAlumno struct {
		carrera string
		filas   []FilaProgreso
	}
	alumnos := make(map[int]*datosAlumno)
	for rows.Next() {
		var id int
		var carreraAlumno sql.NullString
		var idActividad sql.NullInt64
		var estado string
		var calculados, reconocidos sql.NullFloat64
		var minutos, semanas int
		var organizador string
		var horasSemanales float64
		if err := rows.Scan(
			&id, &carreraAlumno, &idActividad, &estado, &calculados, &reconocidos,
			&minutos, &organizador, &semanas, &horasSemanales,
		); err != nil {
			return modelos.ResumenCarreras{}, err
		}
		nombreCarrera := strings.TrimSpace(carreraAlumno.String)
		if nombreCarrera == "" {
			nombreCarrera = "Sin carrera"
		}
		grupo, existe := alumnos[id]
		if !existe {
			grupo = &datosAlumno{carrera: nombreCarrera, filas: make([]FilaProgreso, 0)}
			alumnos[id] = grupo
		}
		if idActividad.Valid {
			fila := FilaProgreso{
				IDActividad:         int(idActividad.Int64),
				Estado:              estado,
				CargaHorariaMinutos: minutos,
				Organizador:         organizador,
				Semanas:             semanas,
				HorasSemanales:      horasSemanales,
			}
			if calculados.Valid {
				fila.CreditosCalculados = &calculados.Float64
			}
			if reconocidos.Valid {
				fila.CreditosReconocidos = &reconocidos.Float64
			}
			grupo.filas = append(grupo.filas, fila)
		}
	}
	if err := rows.Err(); err != nil {
		return modelos.ResumenCarreras{}, err
	}

	reglas := ReglasDeActividades()
	caeesPorCarrera := make(map[string][]int)
	for _, alumno := range alumnos {
		progreso, err := CalcularProgreso(reglas, alumno.filas)
		if err != nil {
			return modelos.ResumenCarreras{}, err
		}
		caeesPorCarrera[alumno.carrera] = append(caeesPorCarrera[alumno.carrera], progreso.TotalAprobado)
	}

	resultado := modelos.ResumenCarreras{
		Carreras: make([]modelos.ResumenCarrera, 0),
		Totales:  modelos.ResumenCarrera{Carrera: "Todas"},
	}
	nombresOrdenados := make([]string, 0, len(caeesPorCarrera))
	for nombre := range caeesPorCarrera {
		nombresOrdenados = append(nombresOrdenados, nombre)
	}
	sort.Strings(nombresOrdenados)

	totalSuma := 0
	totalAlumnos := 0
	totalCompletaron := 0
	for _, nombre := range nombresOrdenados {
		valores := caeesPorCarrera[nombre]
		resumen := calcularResumenCarrera(nombre, valores)
		resultado.Carreras = append(resultado.Carreras, resumen)
		totalSuma += sumaEnteros(valores)
		totalAlumnos += resumen.TotalAlumnos
		totalCompletaron += resumen.Completaron
	}
	resultado.Totales = construirTotales(totalAlumnos, totalSuma, totalCompletaron)
	return resultado, nil
}

func calcularResumenCarrera(carrera string, valores []int) modelos.ResumenCarrera {
	suma := sumaEnteros(valores)
	total := len(valores)
	completaron := 0
	for _, valor := range valores {
		if valor >= 20 {
			completaron++
		}
	}
	promedio := 0.0
	if total > 0 {
		promedio = truncarUnaDecimal(float64(suma) / float64(total))
	}
	porcentaje := 0.0
	if total > 0 {
		porcentaje = truncarUnaDecimal(float64(completaron) * 100 / float64(total))
	}
	return modelos.ResumenCarrera{
		Carrera: carrera, TotalAlumnos: total, PromedioCAE: promedio,
		Completaron: completaron, PorcentajeCumplimiento: porcentaje,
	}
}

func construirTotales(total, suma, completaron int) modelos.ResumenCarrera {
	resumen := modelos.ResumenCarrera{Carrera: "Todas", TotalAlumnos: total, Completaron: completaron}
	if total > 0 {
		resumen.PromedioCAE = truncarUnaDecimal(float64(suma) / float64(total))
		resumen.PorcentajeCumplimiento = truncarUnaDecimal(float64(completaron) * 100 / float64(total))
	}
	return resumen
}

func sumaEnteros(valores []int) int {
	suma := 0
	for _, valor := range valores {
		suma += valor
	}
	return suma
}

func truncarUnaDecimal(valor float64) float64 {
	return math.Trunc(valor*10) / 10
}

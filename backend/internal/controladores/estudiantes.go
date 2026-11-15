// Archivo estudiantes.go
// Lista y busca estudiantes activos para la revision y la administracion.
package controladores

import (
	"fmt"
	"net/http"
	"strings"

	"sistema-cae/internal/modelos"
)

// listarEstudiantes devuelve los estudiantes activos que puede seleccionar un revisor.
func (a *Aplicacion) listarEstudiantes(w http.ResponseWriter, r *http.Request) {
	user, ok := a.obtenerUsuarioAutenticado(w, r)
	if !ok {
		return
	}
	if !esRevisor(user.RoleAcceso) {
		escribirError(w, http.StatusForbidden, "Solo los revisores pueden consultar estudiantes")
		return
	}
	busqueda := strings.TrimSpace(r.URL.Query().Get("buscar"))
	consulta := `
		SELECT ID_USUARIO, NOMBRES, APELLIDOS, NRO_CEDULA, CODIGO_MATRICULA, CARRERA, EMAIL
		FROM USUARIOS
		WHERE ACTIVO = 1 AND LOWER(ROLE_ACCESO) = 'estudiante'
	`
	argumentos := []interface{}{}
	if busqueda != "" {
		patron := "%" + escaparPatronLike(textoSinAcentos(busqueda)) + "%"
		campos := []string{
			"NOMBRES",
			"APELLIDOS",
			"CAST(NRO_CEDULA AS TEXT)",
			"CODIGO_MATRICULA",
			"(NOMBRES || ' ' || APELLIDOS)",
		}
		condiciones := make([]string, 0, len(campos))
		for _, campo := range campos {
			condiciones = append(condiciones, expresionSQLSinAcentos(campo)+` LIKE ? ESCAPE '\'`)
			argumentos = append(argumentos, patron)
		}
		consulta += " AND (" + strings.Join(condiciones, " OR ") + ")"
	}
	consulta += " ORDER BY APELLIDOS COLLATE NOCASE, NOMBRES COLLATE NOCASE LIMIT 50"
	rows, err := a.DB.QueryContext(r.Context(), consulta, argumentos...)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudieron consultar los estudiantes")
		return
	}
	defer rows.Close()
	estudiantes := make([]modelos.EstudianteDisponible, 0)
	for rows.Next() {
		var estudiante modelos.EstudianteDisponible
		if err := rows.Scan(
			&estudiante.IDUsuario, &estudiante.Nombres, &estudiante.Apellidos,
			&estudiante.NroCedula, &estudiante.CodigoMatricula, &estudiante.Carrera, &estudiante.Email,
		); err != nil {
			escribirError(w, http.StatusInternalServerError, "No se pudieron leer los estudiantes")
			return
		}
		estudiantes = append(estudiantes, estudiante)
	}
	if err := rows.Err(); err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudieron leer los estudiantes")
		return
	}
	escribirJSON(w, http.StatusOK, estudiantes)
}

func textoSinAcentos(valor string) string {
	valor = strings.ToLower(valor)
	reemplazar := strings.NewReplacer(
		"á", "a", "à", "a", "ä", "a", "â", "a",
		"é", "e", "è", "e", "ë", "e", "ê", "e",
		"í", "i", "ì", "i", "ï", "i", "î", "i",
		"ó", "o", "ò", "o", "ö", "o", "ô", "o",
		"ú", "u", "ù", "u", "ü", "u", "û", "u",
		"ñ", "n",
	)
	return reemplazar.Replace(valor)
}

func escaparPatronLike(valor string) string {
	reemplazar := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`)
	return reemplazar.Replace(valor)
}

func expresionSQLSinAcentos(columna string) string {
	expresion := "LOWER(" + columna + ")"
	reemplazos := []struct {
		original string
		plano    string
	}{
		{"á", "a"}, {"Á", "a"}, {"à", "a"}, {"À", "a"}, {"ä", "a"}, {"Ä", "a"}, {"â", "a"}, {"Â", "a"},
		{"é", "e"}, {"É", "e"}, {"è", "e"}, {"È", "e"}, {"ë", "e"}, {"Ë", "e"}, {"ê", "e"}, {"Ê", "e"},
		{"í", "i"}, {"Í", "i"}, {"ì", "i"}, {"Ì", "i"}, {"ï", "i"}, {"Ï", "i"}, {"î", "i"}, {"Î", "i"},
		{"ó", "o"}, {"Ó", "o"}, {"ò", "o"}, {"Ò", "o"}, {"ö", "o"}, {"Ö", "o"}, {"ô", "o"}, {"Ô", "o"},
		{"ú", "u"}, {"Ú", "u"}, {"ù", "u"}, {"Ù", "u"}, {"ü", "u"}, {"Ü", "u"}, {"û", "u"}, {"Û", "u"},
		{"ñ", "n"}, {"Ñ", "n"},
	}
	for _, reemplazo := range reemplazos {
		expresion = fmt.Sprintf("REPLACE(%s, '%s', '%s')", expresion, reemplazo.original, reemplazo.plano)
	}
	return expresion
}

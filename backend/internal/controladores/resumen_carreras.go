// Archivo resumen_carreras.go
// AÑADIDO PARA EXAMEN FINAL 1
// Expone el resumen agregado por carrera a los usuarios revisores.
package controladores

import (
	"net/http"
	"strings"

	"sistema-cae/internal/servicios"
)

// obtenerResumenCarreras devuelve indicadores agrupados por carrera.
func (a *Aplicacion) obtenerResumenCarreras(w http.ResponseWriter, r *http.Request) {
	usuario, ok := a.obtenerUsuarioAutenticado(w, r)
	if !ok {
		return
	}
	if !esRevisor(usuario.RoleAcceso) {
		escribirError(w, http.StatusForbidden, "Solo los revisores pueden consultar el resumen por carrera")
		return
	}
	carrera := strings.TrimSpace(r.URL.Query().Get("carrera"))
	if len([]rune(carrera)) > 100 {
		escribirError(w, http.StatusBadRequest, "La carrera no puede superar 100 caracteres")
		return
	}
	resumen, err := servicios.ObtenerResumenCarreras(r.Context(), a.DB, carrera)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "No se pudo calcular el resumen por carrera")
		return
	}
	escribirJSON(w, http.StatusOK, resumen)
}

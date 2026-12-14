// Archivo resumen_carreras_test.go
// AÑADIDO PARA EXAMEN FINAL 1
// Verifica permisos y respuestas HTTP del resumen por carrera.
package controladores

import (
	"net/http"
	"strings"
	"testing"
)

func TestResumenCarrerasPermisosYRespuesta(t *testing.T) {
	db := crearBaseDeDatosDePrueba(t)
	handler := CrearEnrutador(db, "http://localhost:4200")

	sinSesion := realizarPeticionDePrueba(handler, http.MethodGet, "/api/admin/resumen-carreras", "", "", "")
	if sinSesion.Code != http.StatusUnauthorized {
		t.Fatalf("sin sesión = %d, %s", sinSesion.Code, sinSesion.Body.String())
	}

	estudiante := iniciarSesionDePrueba(t, handler, "student@example.test", "student-password")
	comoEstudiante := realizarPeticionDePrueba(handler, http.MethodGet, "/api/admin/resumen-carreras", estudiante, "", "")
	if comoEstudiante.Code != http.StatusForbidden {
		t.Fatalf("estudiante = %d, %s", comoEstudiante.Code, comoEstudiante.Body.String())
	}

	revisor := iniciarSesionDePrueba(t, handler, "reviewer@example.test", "reviewer-password")
	respuesta := realizarPeticionDePrueba(handler, http.MethodGet, "/api/admin/resumen-carreras", revisor, "", "")
	if respuesta.Code != http.StatusOK ||
		!strings.Contains(respuesta.Body.String(), `"carreras"`) ||
		!strings.Contains(respuesta.Body.String(), `"totales"`) ||
		!strings.Contains(respuesta.Body.String(), `"total_alumnos":2`) {
		t.Fatalf("resumen = %d, %s", respuesta.Code, respuesta.Body.String())
	}

	filtroVacio := realizarPeticionDePrueba(handler, http.MethodGet,
		"/api/admin/resumen-carreras?carrera=NoExiste", revisor, "", "")
	if filtroVacio.Code != http.StatusOK || !strings.Contains(filtroVacio.Body.String(), `"carreras":[]`) {
		t.Fatalf("filtro vacío = %d, %s", filtroVacio.Code, filtroVacio.Body.String())
	}

	carreraLarga := strings.Repeat("a", 101)
	muyLarga := realizarPeticionDePrueba(handler, http.MethodGet,
		"/api/admin/resumen-carreras?carrera="+carreraLarga, revisor, "", "")
	if muyLarga.Code != http.StatusBadRequest {
		t.Fatalf("carrera larga = %d, %s", muyLarga.Code, muyLarga.Body.String())
	}
}

// Archivo aplicacion_test.go
// Archivo del Sistema CAE.
package controladores

import (
	"bytes"
	"crypto/pbkdf2"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"sistema-cae/internal/servicios"
)

// TestCicloDeVidaSolicitud comprueba el recorrido de una solicitud y sus documentos.
func TestCicloDeVidaSolicitud(t *testing.T) {
	db := crearBaseDeDatosDePrueba(t)
	handler := CrearEnrutador(db, "http://localhost:4200")

	loginResponse := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/login", "", `{"email":"student@example.test","contrasenha":"student-password"}`, "")
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", loginResponse.Code, loginResponse.Body.String())
	}
	if strings.Contains(loginResponse.Body.String(), "contrasenha") {
		t.Fatal("login response exposed a password field")
	}
	var iniciarSesion struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(loginResponse.Body.Bytes(), &iniciarSesion); err != nil || iniciarSesion.Token == "" {
		t.Fatalf("invalid login response: %v", err)
	}

	var storedPassword string
	if err := db.QueryRow("SELECT CONTRASENHA FROM USUARIOS WHERE ID_USUARIO = 1").Scan(&storedPassword); err != nil {
		t.Fatal(err)
	}
	if storedPassword != "student-password" {
		t.Fatalf("existing password changed after login: %q", storedPassword)
	}

	activities := realizarPeticionDePrueba(handler, http.MethodGet, "/api/actividades", iniciarSesion.Token, "", "http://localhost:4200")
	if activities.Code != http.StatusOK || !strings.Contains(activities.Body.String(), "Cursos o Talleres") {
		t.Fatalf("activity response = %d, %s", activities.Code, activities.Body.String())
	}
	if activities.Header().Get("Access-Control-Allow-Origin") != "http://localhost:4200" {
		t.Fatal("expected frontend CORS origin to be allowed")
	}

	created := realizarPeticionDePrueba(handler, http.MethodPost, "/api/solicitudes", iniciarSesion.Token,
		`{"id_actividad":2,"fecha_actividad":"2026-10-20","nombre_actividad":"Taller de prueba","carga_horaria_en_minutos":120,"carrera":"Ing. Informática"}`, "")
	if created.Code != http.StatusCreated {
		t.Fatalf("create request status = %d, body = %s", created.Code, created.Body.String())
	}
	var result struct {
		ID int64 `json:"id_solicitud_cae"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil || result.ID <= 0 {
		t.Fatalf("invalid create response: %v", err)
	}

	var ownerID int
	if err := db.QueryRow("SELECT ID_USUARIO_SOLICITA FROM SOLICITUDES_CAES WHERE ID_SOLICITUD_CAE = ?", result.ID).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	if ownerID != 1 {
		t.Fatalf("request owner = %d, want authenticated user 1", ownerID)
	}
	var solicitudesGuardadas, detallesGuardados int
	if err := db.QueryRow("SELECT COUNT(*) FROM SOLICITUDES_CAES").Scan(&solicitudesGuardadas); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM DETALLE_SOLICITUDES_CAES").Scan(&detallesGuardados); err != nil {
		t.Fatal(err)
	}
	if solicitudesGuardadas != 1 || detallesGuardados != 1 {
		t.Fatalf("filas guardadas solicitud/detalle = %d/%d", solicitudesGuardadas, detallesGuardados)
	}

	otherLogin := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/login", "", `{"email":"other@example.test","contrasenha":"other-password"}`, "")
	var other struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(otherLogin.Body.Bytes(), &other); err != nil || other.Token == "" {
		t.Fatalf("could not log in second student: %v", err)
	}
	otherRequests := realizarPeticionDePrueba(handler, http.MethodGet, "/api/solicitudes", other.Token, "", "")
	if otherRequests.Code != http.StatusOK || strings.TrimSpace(otherRequests.Body.String()) != "[]" {
		t.Fatalf("student saw another user's requests: %d, %s", otherRequests.Code, otherRequests.Body.String())
	}
	hiddenRequest := realizarPeticionDePrueba(handler, http.MethodGet, "/api/solicitudes/"+numeroComoTextoJSON(result.ID), other.Token, "", "")
	if hiddenRequest.Code != http.StatusNotFound {
		t.Fatalf("other student's request detail status = %d, want 404", hiddenRequest.Code)
	}

	var upload bytes.Buffer
	form := multipart.NewWriter(&upload)
	if err := form.WriteField("tipo_documento", "CERTIFICADO"); err != nil {
		t.Fatal(err)
	}
	file, err := form.CreateFormFile("documento", "certificado.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("%PDF-1.4\ncontenido de prueba")); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/solicitudes/"+numeroComoTextoJSON(result.ID)+"/documentos", &upload)
	request.Header.Set("Authorization", "Bearer "+iniciarSesion.Token)
	request.Header.Set("Content-Type", form.FormDataContentType())
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("upload status = %d, body = %s", response.Code, response.Body.String())
	}
	var documentosGuardados int
	if err := db.QueryRow("SELECT COUNT(*) FROM DETALLE_DOCUMENT_SOLICITUD_CAES").Scan(&documentosGuardados); err != nil {
		t.Fatal(err)
	}
	if documentosGuardados != 1 {
		t.Fatalf("documentos guardados = %d, se esperaba 1", documentosGuardados)
	}
	var uploaded struct {
		ID int64 `json:"id_documento"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &uploaded); err != nil || uploaded.ID <= 0 {
		t.Fatalf("invalid upload response: %v", err)
	}
	download := realizarPeticionDePrueba(handler, http.MethodGet, "/api/documentos/"+numeroComoTextoJSON(uploaded.ID), iniciarSesion.Token, "", "")
	if download.Code != http.StatusOK || download.Body.String() != "%PDF-1.4\ncontenido de prueba" {
		t.Fatalf("download response = %d, %q", download.Code, download.Body.String())
	}
	preview := realizarPeticionDePrueba(
		handler, http.MethodGet, "/api/documentos/"+numeroComoTextoJSON(uploaded.ID)+"?ver=1",
		iniciarSesion.Token, "", "",
	)
	if preview.Code != http.StatusOK || !strings.HasPrefix(preview.Header().Get("Content-Type"), "application/pdf") ||
		!strings.HasPrefix(preview.Header().Get("Content-Disposition"), "inline") ||
		preview.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("preview headers = %d, %v", preview.Code, preview.Header())
	}

	reviewerLogin := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/login", "", `{"email":"reviewer@example.test","contrasenha":"reviewer-password"}`, "")
	var reviewer struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(reviewerLogin.Body.Bytes(), &reviewer); err != nil || reviewer.Token == "" {
		t.Fatalf("could not log in reviewer: %v", err)
	}
	decision := realizarPeticionDePrueba(handler, http.MethodPatch, "/api/solicitudes/"+numeroComoTextoJSON(result.ID)+"/decision",
		reviewer.Token, `{"estado_solicitud":"APROBADO","observaciones":"Documentación revisada"}`, "")
	if decision.Code != http.StatusNoContent {
		t.Fatalf("decision status = %d, body = %s", decision.Code, decision.Body.String())
	}
	repeatedDecision := realizarPeticionDePrueba(handler, http.MethodPatch, "/api/solicitudes/"+numeroComoTextoJSON(result.ID)+"/decision",
		reviewer.Token, `{"estado_solicitud":"RECHAZADO","observaciones":"Ya resuelta"}`, "")
	if repeatedDecision.Code != http.StatusConflict {
		t.Fatalf("second decision status = %d, want 409", repeatedDecision.Code)
	}
	detail := realizarPeticionDePrueba(handler, http.MethodGet, "/api/solicitudes/"+numeroComoTextoJSON(result.ID), iniciarSesion.Token, "", "")
	if detail.Code != http.StatusOK ||
		!strings.Contains(detail.Body.String(), `"estado_solicitud":"APROBADO"`) ||
		!strings.Contains(detail.Body.String(), `"fecha_solicitud":"`) ||
		strings.Contains(detail.Body.String(), `"fecha_solicitud":"2026-10-20T`) ||
		!strings.Contains(detail.Body.String(), `"hora_solicitud":"`) {
		t.Fatalf("student cannot see request decision: %d, %s", detail.Code, detail.Body.String())
	}
}

func TestNuevaSolicitudApareceComoPendienteEnProgreso(t *testing.T) {
	handler := CrearEnrutador(crearBaseDeDatosDePrueba(t), "http://localhost:4200")
	token := iniciarSesionDePrueba(t, handler, "student@example.test", "student-password")
	created := realizarPeticionDePrueba(handler, http.MethodPost, "/api/solicitudes", token,
		`{"id_actividad":2,"fecha_actividad":"2026-10-20","nombre_actividad":"Curso pendiente","horas":40,"carrera":"Ing. Informática"}`, "")
	if created.Code != http.StatusCreated {
		t.Fatalf("crear solicitud = %d, %s", created.Code, created.Body.String())
	}
	progresoResponse := realizarPeticionDePrueba(handler, http.MethodGet, "/api/progreso", token, "", "")
	if progresoResponse.Code != http.StatusOK {
		t.Fatalf("consultar progreso = %d, %s", progresoResponse.Code, progresoResponse.Body.String())
	}
	var progreso struct {
		Pendientes  float64 `json:"pendientes_estimado"`
		Solicitudes struct {
			Pendientes int `json:"pendientes"`
			EnRevision int `json:"en_revision"`
			Total      int `json:"total"`
		} `json:"solicitudes"`
		Actividades []struct {
			ID        int     `json:"id_actividad"`
			Pendiente float64 `json:"pendiente"`
		} `json:"por_actividad"`
	}
	if err := json.Unmarshal(progresoResponse.Body.Bytes(), &progreso); err != nil {
		t.Fatal(err)
	}
	if progreso.Pendientes != 2.5 {
		t.Fatalf("pendientes estimados = %v, se esperaba 2.5", progreso.Pendientes)
	}
	if progreso.Solicitudes.Pendientes != 1 || progreso.Solicitudes.EnRevision != 0 ||
		progreso.Solicitudes.Total != 1 {
		t.Fatalf("conteo de solicitudes = %+v", progreso.Solicitudes)
	}
	for _, actividad := range progreso.Actividades {
		if actividad.ID == 2 {
			if actividad.Pendiente != 2.5 {
				t.Fatalf("pendiente de cursos = %v, se esperaba 2.5", actividad.Pendiente)
			}
			return
		}
	}
	t.Fatal("no se encontró la actividad de cursos en el progreso")
}

func TestProgresoCalculaSolicitudesAntiguasSinCreditos(t *testing.T) {
	db := crearBaseDeDatosDePrueba(t)
	handler := CrearEnrutador(db, "http://localhost:4200")
	token := iniciarSesionDePrueba(t, handler, "student@example.test", "student-password")
	created := realizarPeticionDePrueba(handler, http.MethodPost, "/api/solicitudes", token,
		`{"id_actividad":2,"fecha_actividad":"2026-10-20","nombre_actividad":"Curso antiguo","horas":32,"carrera":"Ing. Informática"}`, "")
	if created.Code != http.StatusCreated {
		t.Fatalf("crear solicitud = %d, %s", created.Code, created.Body.String())
	}
	if _, err := db.Exec("UPDATE DETALLE_SOLICITUDES_CAES SET CREDITOS_CALCULADOS = NULL"); err != nil {
		t.Fatal(err)
	}
	progresoResponse := realizarPeticionDePrueba(handler, http.MethodGet, "/api/progreso", token, "", "")
	if progresoResponse.Code != http.StatusOK || !strings.Contains(progresoResponse.Body.String(), `"pendientes_estimado":2`) {
		t.Fatalf("progreso de solicitud antigua = %d, %s", progresoResponse.Code, progresoResponse.Body.String())
	}
}

func TestCambiosEstadoReaperturaYCreditosReconocidos(t *testing.T) {
	db := crearBaseDeDatosDePrueba(t)
	handler := CrearEnrutador(db, "http://localhost:4200")
	alumno := iniciarSesionDePrueba(t, handler, "student@example.test", "student-password")
	revisor := iniciarSesionDePrueba(t, handler, "reviewer@example.test", "reviewer-password")
	id := crearSolicitudDePrueba(t, handler, alumno, 2, "Curso ajustado", "2026-10-20", 32, "")
	path := "/api/solicitudes/" + numeroComoTextoJSON(id) + "/estado"

	denegada := realizarPeticionDePrueba(handler, http.MethodPatch, path, alumno,
		`{"estado":"EN_REVISION"}`, "")
	if denegada.Code != http.StatusForbidden {
		t.Fatalf("cambio de estado por alumno = %d, se esperaba 403", denegada.Code)
	}
	for _, estado := range []string{"EN_REVISION", "PENDIENTE", "EN_REVISION"} {
		respuesta := realizarPeticionDePrueba(handler, http.MethodPatch, path, revisor,
			`{"estado":"`+estado+`"}`, "")
		if respuesta.Code != http.StatusOK {
			t.Fatalf("cambio a %s = %d, %s", estado, respuesta.Code, respuesta.Body.String())
		}
	}
	ajusteIncompleto := realizarPeticionDePrueba(handler, http.MethodPatch, path, revisor,
		`{"estado":"APROBADO","creditos_reconocidos":1.5}`, "")
	if ajusteIncompleto.Code != http.StatusBadRequest {
		t.Fatalf("aprobación sin justificación = %d, se esperaba 400", ajusteIncompleto.Code)
	}
	aprobacion := realizarPeticionDePrueba(handler, http.MethodPatch, path, revisor,
		`{"estado":"APROBADO","creditos_reconocidos":1.59,"justificacion_ajuste":"Ajuste Art. 7"}`, "")
	if aprobacion.Code != http.StatusOK || !strings.Contains(aprobacion.Body.String(), `"creditos_reconocidos":1.5`) {
		t.Fatalf("aprobación ajustada = %d, %s", aprobacion.Code, aprobacion.Body.String())
	}
	directa := realizarPeticionDePrueba(handler, http.MethodPatch, path, revisor,
		`{"estado":"RECHAZADO","observaciones":"Cambio directo"}`, "")
	if directa.Code != http.StatusConflict {
		t.Fatalf("transición directa aprobada a rechazada = %d, se esperaba 409", directa.Code)
	}
	sinMotivo := realizarPeticionDePrueba(handler, http.MethodPatch, path, revisor,
		`{"estado":"EN_REVISION"}`, "")
	if sinMotivo.Code != http.StatusBadRequest {
		t.Fatalf("reapertura sin motivo = %d, se esperaba 400", sinMotivo.Code)
	}
	reabierta := realizarPeticionDePrueba(handler, http.MethodPatch, path, revisor,
		`{"estado":"EN_REVISION","observaciones":"Aprobada por error"}`, "")
	if reabierta.Code != http.StatusOK || !strings.Contains(reabierta.Body.String(), `"estado_solicitud":"EN_REVISION"`) {
		t.Fatalf("reapertura = %d, %s", reabierta.Code, reabierta.Body.String())
	}
	var estado string
	var fecha, reconocido sql.NullString
	var revisorID sql.NullInt64
	if err := db.QueryRow(`
		SELECT s.ESTADO_SOLICITUD, s.FECHA_APROBACION_O_RECHAZO,
		       s.ID_USUARIO_APRUEBA_O_RECHAZA, d.CREDITOS_RECONOCIDOS
		FROM SOLICITUDES_CAES s JOIN DETALLE_SOLICITUDES_CAES d
		  ON d.ID_SOLICITUD_CAE = s.ID_SOLICITUD_CAE
		WHERE s.ID_SOLICITUD_CAE = ?
	`, id).Scan(&estado, &fecha, &revisorID, &reconocido); err != nil {
		t.Fatal(err)
	}
	if estado != "EN_REVISION" || fecha.Valid || revisorID.Valid || reconocido.Valid {
		t.Fatalf("datos no limpiados al reabrir: %q, %v, %v, %v", estado, fecha, revisorID, reconocido)
	}
	progreso := realizarPeticionDePrueba(handler, http.MethodGet, "/api/progreso", alumno, "", "")
	if progreso.Code != http.StatusOK ||
		!strings.Contains(progreso.Body.String(), `"total_aprobado":0`) ||
		!strings.Contains(progreso.Body.String(), `"pendientes":0,"en_revision":1`) {
		t.Fatalf("créditos después de reapertura = %d, %s", progreso.Code, progreso.Body.String())
	}
	rechazoSinMotivo := realizarPeticionDePrueba(handler, http.MethodPatch, path, revisor,
		`{"estado":"RECHAZADO"}`, "")
	if rechazoSinMotivo.Code != http.StatusBadRequest {
		t.Fatalf("rechazo sin observación = %d, se esperaba 400", rechazoSinMotivo.Code)
	}
	rechazo := realizarPeticionDePrueba(handler, http.MethodPatch, path, revisor,
		`{"estado":"RECHAZADO","observaciones":"Falta documentación"}`, "")
	if rechazo.Code != http.StatusOK {
		t.Fatalf("rechazo con motivo = %d, %s", rechazo.Code, rechazo.Body.String())
	}
	reaperturaRechazada := realizarPeticionDePrueba(handler, http.MethodPatch, path, revisor,
		`{"estado":"EN_REVISION","observaciones":"Se rechazó por error"}`, "")
	if reaperturaRechazada.Code != http.StatusOK {
		t.Fatalf("reabrir rechazo = %d, %s", reaperturaRechazada.Code, reaperturaRechazada.Body.String())
	}
	aprobacionFinal := realizarPeticionDePrueba(handler, http.MethodPatch, path, revisor,
		`{"estado":"APROBADO"}`, "")
	if aprobacionFinal.Code != http.StatusOK ||
		!strings.Contains(aprobacionFinal.Body.String(), `"creditos_reconocidos":2`) {
		t.Fatalf("aprobación final = %d, %s", aprobacionFinal.Code, aprobacionFinal.Body.String())
	}
	historial := realizarPeticionDePrueba(
		handler, http.MethodGet, "/api/solicitudes/"+numeroComoTextoJSON(id)+"/historial", alumno, "", "",
	)
	if historial.Code != http.StatusOK ||
		!strings.Contains(historial.Body.String(), `"observacion":"Aprobada por error"`) ||
		!strings.Contains(historial.Body.String(), `"nombre_usuario":"Revisor Uno"`) ||
		!strings.Contains(historial.Body.String(), `"rol_usuario":"dir_academica"`) {
		t.Fatalf("historial visible para el alumno = %d, %s", historial.Code, historial.Body.String())
	}
	var cantidadHistorial int
	if err := db.QueryRow(
		"SELECT COUNT(*) FROM HISTORIAL_SOLICITUDES_CAES WHERE ID_SOLICITUD_CAE = ?", id,
	).Scan(&cantidadHistorial); err != nil {
		t.Fatal(err)
	}
	if cantidadHistorial != 9 {
		t.Fatalf("cambios históricos = %d, se esperaban 9", cantidadHistorial)
	}
}

func TestAprobacionRechazaActividadDuplicada(t *testing.T) {
	db := crearBaseDeDatosDePrueba(t)
	handler := CrearEnrutador(db, "http://localhost:4200")
	alumno := iniciarSesionDePrueba(t, handler, "student@example.test", "student-password")
	revisor := iniciarSesionDePrueba(t, handler, "reviewer@example.test", "reviewer-password")
	primera := crearSolicitudDePrueba(t, handler, alumno, 2, "Curso duplicado", "2026-10-20", 32, "")
	segunda := crearSolicitudDePrueba(t, handler, alumno, 2, "Curso duplicado", "2026-10-21", 32, "")
	if _, err := db.Exec(`
		UPDATE DETALLE_SOLICITUDES_CAES SET FECHA_ACTIVIDAD = '2026-10-20'
		WHERE ID_SOLICITUD_CAE = ?
	`, segunda); err != nil {
		t.Fatal(err)
	}
	aprobar := func(id int64) *httptest.ResponseRecorder {
		return realizarPeticionDePrueba(handler, http.MethodPatch,
			"/api/solicitudes/"+numeroComoTextoJSON(id)+"/estado", revisor,
			`{"estado":"APROBADO"}`, "")
	}
	if respuesta := aprobar(primera); respuesta.Code != http.StatusOK {
		t.Fatalf("primera aprobación = %d, %s", respuesta.Code, respuesta.Body.String())
	}
	if respuesta := aprobar(segunda); respuesta.Code != http.StatusConflict ||
		!strings.Contains(respuesta.Body.String(), "Esta actividad ya fue reconocida") {
		t.Fatalf("actividad duplicada = %d, %s", respuesta.Code, respuesta.Body.String())
	}
}

func TestEndpointsAdministrativosResumenSeguimientoYFiltros(t *testing.T) {
	db := crearBaseDeDatosDePrueba(t)
	handler := CrearEnrutador(db, "http://localhost:4200")
	alumnoUno := iniciarSesionDePrueba(t, handler, "student@example.test", "student-password")
	alumnoDos := iniciarSesionDePrueba(t, handler, "other@example.test", "other-password")
	revisor := iniciarSesionDePrueba(t, handler, "reviewer@example.test", "reviewer-password")
	pendiente := crearSolicitudDePrueba(t, handler, alumnoUno, 2, "Curso uno", "2026-10-20", 32, "")
	enRevision := crearSolicitudDePrueba(t, handler, alumnoDos, 5, "Pasantía dos", "2026-10-21", 96, "")
	marcar := realizarPeticionDePrueba(handler, http.MethodPatch,
		"/api/solicitudes/"+numeroComoTextoJSON(enRevision)+"/estado", revisor,
		`{"estado":"EN_REVISION"}`, "")
	if marcar.Code != http.StatusOK {
		t.Fatalf("marcar en revisión = %d, %s", marcar.Code, marcar.Body.String())
	}

	resumen := realizarPeticionDePrueba(handler, http.MethodGet, "/api/admin/resumen", revisor, "", "")
	if resumen.Code != http.StatusOK ||
		!strings.Contains(resumen.Body.String(), `"pendientes":1`) ||
		!strings.Contains(resumen.Body.String(), `"en_revision":1`) ||
		!strings.Contains(resumen.Body.String(), `"alumnos_activos":2`) {
		t.Fatalf("resumen administrativo = %d, %s", resumen.Code, resumen.Body.String())
	}
	seguimiento := realizarPeticionDePrueba(handler, http.MethodGet,
		"/api/admin/seguimiento?buscar=1002&solo_pendientes=1", revisor, "", "")
	if seguimiento.Code != http.StatusOK ||
		!strings.Contains(seguimiento.Body.String(), `"nro_cedula":1002`) ||
		!strings.Contains(seguimiento.Body.String(), `"solicitudes_pendientes":1`) ||
		strings.Contains(seguimiento.Body.String(), `"nro_cedula":1001`) {
		t.Fatalf("seguimiento por cédula = %d, %s", seguimiento.Code, seguimiento.Body.String())
	}
	listado := realizarPeticionDePrueba(handler, http.MethodGet,
		"/api/solicitudes?estado=PENDIENTE&buscar=Estudiante%20Uno&id_actividad=2&carrera=Ing.%20Inform%C3%A1tica&desde="+time.Now().Format("2006-01-02")+"&hasta="+time.Now().Format("2006-01-02"),
		revisor, "", "")
	if listado.Code != http.StatusOK ||
		!strings.Contains(listado.Body.String(), `"id_solicitud_cae":`+numeroComoTextoJSON(pendiente)) ||
		!strings.Contains(listado.Body.String(), `"solicitante_cedula":1001`) ||
		!strings.Contains(listado.Body.String(), `"solicitante_matricula":"A001"`) {
		t.Fatalf("filtros de solicitudes = %d, %s", listado.Code, listado.Body.String())
	}
	filtroEstudiante := realizarPeticionDePrueba(handler, http.MethodGet,
		"/api/solicitudes?buscar=1002&id_usuario=2&estado=EN_REVISION", alumnoUno, "", "")
	if filtroEstudiante.Code != http.StatusOK || strings.TrimSpace(filtroEstudiante.Body.String()) != "[]" {
		t.Fatalf("filtros del alumno alteraron el alcance: %d, %s", filtroEstudiante.Code, filtroEstudiante.Body.String())
	}
	for _, endpoint := range []string{"/api/admin/resumen", "/api/admin/seguimiento"} {
		respuesta := realizarPeticionDePrueba(handler, http.MethodGet, endpoint, alumnoUno, "", "")
		if respuesta.Code != http.StatusForbidden {
			t.Fatalf("%s para estudiante = %d, se esperaba 403", endpoint, respuesta.Code)
		}
	}
	fechaInvalida := realizarPeticionDePrueba(handler, http.MethodGet,
		"/api/solicitudes?desde=14-11-2026", revisor, "", "")
	if fechaInvalida.Code != http.StatusBadRequest {
		t.Fatalf("fecha de filtro inválida = %d, se esperaba 400", fechaInvalida.Code)
	}
}

func crearSolicitudDePrueba(
	t *testing.T,
	handler http.Handler,
	token string,
	idActividad int,
	nombre string,
	fecha string,
	horas int,
	idUsuario string,
) int64 {
	t.Helper()
	destinatario := ""
	if idUsuario != "" {
		destinatario = `,"id_usuario_solicitante":` + idUsuario
	}
	body := `{"id_actividad":` + strconv.Itoa(idActividad) +
		`,"fecha_actividad":"` + fecha +
		`","nombre_actividad":"` + nombre +
		`","horas":` + strconv.Itoa(horas) +
		`,"carrera":"Ing. Informática"` + destinatario + `}`
	respuesta := realizarPeticionDePrueba(handler, http.MethodPost, "/api/solicitudes", token, body, "")
	if respuesta.Code != http.StatusCreated {
		t.Fatalf("crear solicitud de prueba = %d, %s", respuesta.Code, respuesta.Body.String())
	}
	var creada struct {
		ID int64 `json:"id_solicitud_cae"`
	}
	if err := json.Unmarshal(respuesta.Body.Bytes(), &creada); err != nil {
		t.Fatal(err)
	}
	return creada.ID
}

// TestAutenticacionYCORS verifica el acceso, las credenciales y los orígenes permitidos.
func TestAutenticacionYCORS(t *testing.T) {
	handler := CrearEnrutador(crearBaseDeDatosDePrueba(t), "http://localhost:4200")

	documentLogin := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/login", "",
		`{"nro_cedula":"1001","contrasenha":"student-password"}`, "")
	if documentLogin.Code != http.StatusOK || !strings.Contains(documentLogin.Body.String(), `"nro_cedula":1001`) {
		t.Fatalf("document login response = %d, %s", documentLogin.Code, documentLogin.Body.String())
	}
	unauthorized := realizarPeticionDePrueba(handler, http.MethodGet, "/api/solicitudes", "", "", "")
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated request status = %d, want 401", unauthorized.Code)
	}
	wrongPassword := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/login", "", `{"email":"student@example.test","contrasenha":"wrong"}`, "")
	if wrongPassword.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d, want 401", wrongPassword.Code)
	}
	forbiddenOrigin := realizarPeticionDePrueba(handler, http.MethodGet, "/api/health", "", "", "https://not-allowed.example")
	if forbiddenOrigin.Code != http.StatusForbidden {
		t.Fatalf("unapproved CORS origin status = %d, want 403", forbiddenOrigin.Code)
	}
	preflight := realizarPeticionDePrueba(handler, http.MethodOptions, "/api/solicitudes", "", "", "http://localhost:4200")
	if preflight.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", preflight.Code)
	}
}

func TestCrearSolicitudAyudantia(t *testing.T) {
	db := crearBaseDeDatosDePrueba(t)
	handler := CrearEnrutador(db, "http://localhost:4200")
	login := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/login", "",
		`{"email":"student@example.test","contrasenha":"student-password"}`, "")
	var sesion struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &sesion); err != nil || sesion.Token == "" {
		t.Fatalf("no se pudo iniciar sesión: %v", err)
	}

	response := realizarPeticionDePrueba(handler, http.MethodPost, "/api/solicitudes", sesion.Token,
		`{"id_actividad":4,"materia":"Álgebra","semanas":8,"horas_semanales":3,"carrera":"Ing. Informática"}`, "")
	if response.Code != http.StatusCreated {
		t.Fatalf("crear ayudantía = %d, %s", response.Code, response.Body.String())
	}
	var carga, semanas int
	var creditos, horasSemanales float64
	var materia string
	if err := db.QueryRow(`
		SELECT CARGA_HORARIA_EN_MINUTOS, CREDITOS_CALCULADOS, MATERIA, SEMANAS, HORAS_SEMANALES
		FROM DETALLE_SOLICITUDES_CAES
	`).Scan(&carga, &creditos, &materia, &semanas, &horasSemanales); err != nil {
		t.Fatal(err)
	}
	if carga != 1440 || creditos != 3 || materia != "Álgebra" || semanas != 8 || horasSemanales != 3 {
		t.Fatalf("detalle ayudantía incorrecto: carga=%d créditos=%v materia=%q semanas=%d horas=%v",
			carga, creditos, materia, semanas, horasSemanales)
	}
}

func TestCrearConferenciaSinOrganizador(t *testing.T) {
	handler := CrearEnrutador(crearBaseDeDatosDePrueba(t), "http://localhost:4200")
	login := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/login", "",
		`{"email":"student@example.test","contrasenha":"student-password"}`, "")
	var sesion struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &sesion); err != nil || sesion.Token == "" {
		t.Fatalf("no se pudo iniciar sesión: %v", err)
	}
	response := realizarPeticionDePrueba(handler, http.MethodPost, "/api/solicitudes", sesion.Token,
		`{"id_actividad":3,"fecha_actividad":"2026-10-20","nombre_actividad":"Congreso","horas":24,"carrera":"Ing. Informática"}`, "")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("conferencia sin organizador = %d, se esperaba 400: %s", response.Code, response.Body.String())
	}
}

func TestCrearSolicitudDuplicada(t *testing.T) {
	db := crearBaseDeDatosDePrueba(t)
	handler := CrearEnrutador(db, "http://localhost:4200")
	login := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/login", "",
		`{"email":"student@example.test","contrasenha":"student-password"}`, "")
	var sesion struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &sesion); err != nil || sesion.Token == "" {
		t.Fatalf("no se pudo iniciar sesión: %v", err)
	}
	body := `{"id_actividad":2,"fecha_actividad":"2026-10-20","nombre_actividad":"  Taller de prueba ","horas":24,"carrera":"Ing. Informática"}`
	first := realizarPeticionDePrueba(handler, http.MethodPost, "/api/solicitudes", sesion.Token, body, "")
	if first.Code != http.StatusCreated {
		t.Fatalf("primera solicitud = %d, %s", first.Code, first.Body.String())
	}
	second := realizarPeticionDePrueba(handler, http.MethodPost, "/api/solicitudes", sesion.Token,
		`{"id_actividad":2,"fecha_actividad":"2026-10-20","nombre_actividad":"taller de prueba","horas":24,"carrera":"Ing. Informática"}`, "")
	if second.Code != http.StatusConflict || !strings.Contains(second.Body.String(), "Ya existe una solicitud") {
		t.Fatalf("duplicado = %d, %s", second.Code, second.Body.String())
	}
}

func TestRevisorCreaSolicitudParaEstudiante(t *testing.T) {
	db := crearBaseDeDatosDePrueba(t)
	handler := CrearEnrutador(db, "http://localhost:4200")
	reviewer := iniciarSesionDePrueba(t, handler, "reviewer@example.test", "reviewer-password")
	response := realizarPeticionDePrueba(handler, http.MethodPost, "/api/solicitudes", reviewer,
		`{"id_actividad":2,"fecha_actividad":"2026-10-20","nombre_actividad":"Curso cargado","horas":32,"carrera":"Ing. Informática","id_usuario_solicitante":1}`, "")
	if response.Code != http.StatusCreated {
		t.Fatalf("crear solicitud para estudiante = %d, %s", response.Code, response.Body.String())
	}
	var propietario, cargador int
	if err := db.QueryRow("SELECT ID_USUARIO_SOLICITA, ID_USUARIO_CARGA FROM SOLICITUDES_CAES").Scan(&propietario, &cargador); err != nil {
		t.Fatal(err)
	}
	if propietario != 1 || cargador != 3 {
		t.Fatalf("propietario/cargador = %d/%d, se esperaba 1/3", propietario, cargador)
	}
	listado := realizarPeticionDePrueba(handler, http.MethodGet, "/api/solicitudes", reviewer, "", "")
	if listado.Code != http.StatusOK ||
		!strings.Contains(listado.Body.String(), `"carrera":"Ing. Informática"`) ||
		!strings.Contains(listado.Body.String(), `"cargado_por_nombre":"Revisor Uno"`) {
		t.Fatalf("listado de solicitud cargada = %d, %s", listado.Code, listado.Body.String())
	}
}

func TestPermisosIDUsuarioSolicitante(t *testing.T) {
	handler := CrearEnrutador(crearBaseDeDatosDePrueba(t), "http://localhost:4200")
	student := iniciarSesionDePrueba(t, handler, "student@example.test", "student-password")
	studentResponse := realizarPeticionDePrueba(handler, http.MethodPost, "/api/solicitudes", student,
		`{"id_actividad":2,"fecha_actividad":"2026-10-20","nombre_actividad":"Curso","horas":16,"carrera":"Ing. Informática","id_usuario_solicitante":2}`, "")
	if studentResponse.Code != http.StatusForbidden {
		t.Fatalf("estudiante usando id_usuario_solicitante = %d, se esperaba 403", studentResponse.Code)
	}

	reviewer := iniciarSesionDePrueba(t, handler, "reviewer@example.test", "reviewer-password")
	reviewerResponse := realizarPeticionDePrueba(handler, http.MethodPost, "/api/solicitudes", reviewer,
		`{"id_actividad":2,"fecha_actividad":"2026-10-20","nombre_actividad":"Curso","horas":16,"carrera":"Ing. Informática"}`, "")
	if reviewerResponse.Code != http.StatusBadRequest {
		t.Fatalf("revisor sin destinatario = %d, se esperaba 400", reviewerResponse.Code)
	}
}

func TestListarEstudiantesConBusqueda(t *testing.T) {
	db := crearBaseDeDatosDePrueba(t)
	handler := CrearEnrutador(db, "http://localhost:4200")
	reviewer := iniciarSesionDePrueba(t, handler, "reviewer@example.test", "reviewer-password")
	response := realizarPeticionDePrueba(handler, http.MethodGet, "/api/estudiantes?buscar=1002", reviewer, "", "")
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"nro_cedula":1002`) {
		t.Fatalf("búsqueda de estudiantes = %d, %s", response.Code, response.Body.String())
	}
	if _, err := db.Exec("UPDATE USUARIOS SET NOMBRES = 'José', APELLIDOS = 'Peña' WHERE ID_USUARIO = 2"); err != nil {
		t.Fatal(err)
	}
	acentoOmitido := realizarPeticionDePrueba(handler, http.MethodGet, "/api/estudiantes?buscar=JOSE%20PENA", reviewer, "", "")
	if acentoOmitido.Code != http.StatusOK || !strings.Contains(acentoOmitido.Body.String(), `"id_usuario":2`) {
		t.Fatalf("búsqueda sin tildes = %d, %s", acentoOmitido.Code, acentoOmitido.Body.String())
	}
	student := iniciarSesionDePrueba(t, handler, "student@example.test", "student-password")
	denied := realizarPeticionDePrueba(handler, http.MethodGet, "/api/estudiantes", student, "", "")
	if denied.Code != http.StatusForbidden {
		t.Fatalf("estudiante consultando listado = %d, se esperaba 403", denied.Code)
	}
}

func iniciarSesionDePrueba(t *testing.T, handler http.Handler, email, password string) string {
	t.Helper()
	response := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/login", "",
		`{"email":"`+email+`","contrasenha":"`+password+`"}`, "")
	if response.Code != http.StatusOK {
		t.Fatalf("inicio de sesión de prueba = %d, %s", response.Code, response.Body.String())
	}
	var sesion struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &sesion); err != nil || sesion.Token == "" {
		t.Fatalf("respuesta de sesión inválida: %v", err)
	}
	return sesion.Token
}

func TestProgresoAplicaTopesYTruncado(t *testing.T) {
	db := crearBaseDeDatosDePrueba(t)
	handler := CrearEnrutador(db, "http://localhost:4200")
	for _, solicitud := range []struct {
		actividad int
		estado    string
		creditos  float64
	}{
		{1, "APROBADO", 5.7},
		{2, "APROBADO", 0.7},
		{8, "APROBADO", 0.8},
		{3, "PENDIENTE", 2.5},
		{4, "EN_REVISION", 0.4},
		{5, "RECHAZADO", 1.8},
	} {
		result, err := db.Exec(`
			INSERT INTO SOLICITUDES_CAES
				(FECHA_SOLICITUD, HORA_SOLICITUD, ID_ACTIVIDAD, ID_USUARIO_SOLICITA, ESTADO_SOLICITUD)
			VALUES ('2026-10-20', '10:00:00', ?, 1, ?)
		`, solicitud.actividad, solicitud.estado)
		if err != nil {
			t.Fatal(err)
		}
		id, err := result.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`
			INSERT INTO DETALLE_SOLICITUDES_CAES
				(ID_SOLICITUD_CAE, FECHA_ACTIVIDAD, ACTIVIDAD, CARGA_HORARIA_EN_MINUTOS, CREDITOS_CALCULADOS)
			VALUES (?, '2026-10-20', 'Actividad de prueba', 60, ?)
		`, id, solicitud.creditos); err != nil {
			t.Fatal(err)
		}
	}
	login := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/login", "",
		`{"email":"student@example.test","contrasenha":"student-password"}`, "")
	var sesion struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &sesion); err != nil || sesion.Token == "" {
		t.Fatalf("no se pudo iniciar sesión: %v", err)
	}
	response := realizarPeticionDePrueba(handler, http.MethodGet, "/api/progreso", sesion.Token, "", "")
	if response.Code != http.StatusOK {
		t.Fatalf("progreso = %d, %s", response.Code, response.Body.String())
	}
	var progreso struct {
		Meta                    int     `json:"meta"`
		TotalAprobado           int     `json:"total_aprobado"`
		TotalAprobadoSinTruncar float64 `json:"total_aprobado_sin_truncar"`
		Faltan                  float64 `json:"faltan"`
		Porcentaje              int     `json:"porcentaje"`
		PendientesEstimado      float64 `json:"pendientes_estimado"`
		RechazadoEstimado       float64 `json:"rechazado_estimado"`
		PorActividad            []struct {
			IDActividad int     `json:"id_actividad"`
			Aprobado    float64 `json:"aprobado"`
			Computable  float64 `json:"computable"`
			Tope        float64 `json:"tope"`
		} `json:"por_actividad"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &progreso); err != nil {
		t.Fatal(err)
	}
	if progreso.Meta != 20 || progreso.TotalAprobado != 6 || progreso.TotalAprobadoSinTruncar != 6.5 ||
		progreso.Faltan != 14 || progreso.Porcentaje != 30 ||
		progreso.PendientesEstimado != 2.9 || progreso.RechazadoEstimado != 1.8 {
		t.Fatalf("resumen de progreso incorrecto: %+v", progreso)
	}
	if len(progreso.PorActividad) != 8 || progreso.PorActividad[0].Aprobado != 5.7 ||
		progreso.PorActividad[0].Computable != 5 || progreso.PorActividad[0].Tope != 5 {
		t.Fatalf("topes o actividades incorrectos: %+v", progreso.PorActividad)
	}
}

// TestRegistroYAdministracionUsuarios comprueba el registro y las acciones administrativas.
func TestRegistroYAdministracionUsuarios(t *testing.T) {
	db := crearBaseDeDatosDePrueba(t)
	handler := CrearEnrutador(db, "http://localhost:4200")

	unauthenticated := realizarPeticionDePrueba(handler, http.MethodGet, "/api/usuarios", "", "", "")
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated user list status = %d, want 401", unauthenticated.Code)
	}
	studentLogin := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/login", "",
		`{"nro_cedula":"1001","contrasenha":"student-password"}`, "")
	var student struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(studentLogin.Body.Bytes(), &student); err != nil || student.Token == "" {
		t.Fatalf("could not log in student: %v", err)
	}
	studentAccess := realizarPeticionDePrueba(handler, http.MethodGet, "/api/usuarios", student.Token, "", "")
	if studentAccess.Code != http.StatusForbidden {
		t.Fatalf("student user management status = %d, want 403", studentAccess.Code)
	}
	pendingAccess := realizarPeticionDePrueba(handler, http.MethodGet, "/api/usuarios/pendientes", student.Token, "", "")
	if pendingAccess.Code != http.StatusForbidden {
		t.Fatalf("student pending user list status = %d, want 403", pendingAccess.Code)
	}
	createDenied := realizarPeticionDePrueba(handler, http.MethodPost, "/api/usuarios", student.Token, `{}`, "")
	if createDenied.Code != http.StatusForbidden {
		t.Fatalf("student create user status = %d, want 403", createDenied.Code)
	}
	adminLogin := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/login", "",
		`{"nro_cedula":"1003","contrasenha":"reviewer-password"}`, "")
	var admin struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(adminLogin.Body.Bytes(), &admin); err != nil || admin.Token == "" {
		t.Fatalf("could not log in reviewer: %v", err)
	}

	invalidCareer := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/register", "", `{
		"nro_cedula":"1006","nombres":"Persona","apellidos":"Fuera",
		"codigo_matricula":"P006","email":"career@example.test",
		"telefono_celular":"099000006","contrasenha":"pending-password",
		"role_acceso":"estudiante","carrera":"Otra carrera"
	}`, "")
	if invalidCareer.Code != http.StatusBadRequest {
		t.Fatalf("invalid registration career status = %d, want 400", invalidCareer.Code)
	}
	registration := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/register", "", `{
		"nro_cedula":"1004","nombres":"Persona","apellidos":"Pendiente",
		"codigo_matricula":"P004","email":"pending@example.test",
		"telefono_celular":"099000004","contrasenha":"pending-password",
		"role_acceso":"estudiante","carrera":"Ing. Informática"
	}`, "")
	if registration.Code != http.StatusCreated {
		t.Fatalf("registration status = %d, body = %s", registration.Code, registration.Body.String())
	}
	var pendingPassword string
	if err := db.QueryRow("SELECT CONTRASENHA FROM USUARIOS_PENDIENTES WHERE NRO_CEDULA = 1004").Scan(&pendingPassword); err != nil {
		t.Fatal(err)
	}
	if pendingPassword != "pending-password" {
		t.Fatalf("pending password = %q, want visible password", pendingPassword)
	}
	loginBeforeApproval := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/login", "",
		`{"nro_cedula":"1004","contrasenha":"pending-password"}`, "")
	if loginBeforeApproval.Code != http.StatusUnauthorized {
		t.Fatalf("pending user login status = %d, want 401", loginBeforeApproval.Code)
	}

	pendingResponse := realizarPeticionDePrueba(handler, http.MethodGet, "/api/usuarios/pendientes", admin.Token, "", "")
	if pendingResponse.Code != http.StatusOK || strings.Contains(pendingResponse.Body.String(), "contrasenha") ||
		!strings.Contains(pendingResponse.Body.String(), `"estado":"PENDIENTE"`) {
		t.Fatalf("pending user list = %d, %s", pendingResponse.Code, pendingResponse.Body.String())
	}
	var pending []struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(pendingResponse.Body.Bytes(), &pending); err != nil || len(pending) != 1 {
		t.Fatalf("invalid pending user list: %v", err)
	}
	reject := realizarPeticionDePrueba(handler, http.MethodPatch, "/api/usuarios/pendientes/"+numeroComoTextoJSON(int64(pending[0].ID))+"/estado",
		admin.Token, `{"estado":"RECHAZADO"}`, "")
	if reject.Code != http.StatusNoContent {
		t.Fatalf("reject pending user status = %d, %s", reject.Code, reject.Body.String())
	}
	loginRejected := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/login", "",
		`{"nro_cedula":"1004","contrasenha":"pending-password"}`, "")
	if loginRejected.Code != http.StatusUnauthorized {
		t.Fatalf("rejected user login status = %d, want 401", loginRejected.Code)
	}
	reopen := realizarPeticionDePrueba(handler, http.MethodPatch, "/api/usuarios/pendientes/"+numeroComoTextoJSON(int64(pending[0].ID))+"/estado",
		admin.Token, `{"estado":"PENDIENTE"}`, "")
	if reopen.Code != http.StatusNoContent {
		t.Fatalf("reopen pending user status = %d, %s", reopen.Code, reopen.Body.String())
	}
	approve := realizarPeticionDePrueba(handler, http.MethodPatch, "/api/usuarios/pendientes/"+numeroComoTextoJSON(int64(pending[0].ID))+"/estado",
		admin.Token, `{"estado":"APROBADO"}`, "")
	if approve.Code != http.StatusNoContent {
		t.Fatalf("approve pending user status = %d, %s", approve.Code, approve.Body.String())
	}
	var approvedPassword string
	if err := db.QueryRow("SELECT CONTRASENHA FROM USUARIOS WHERE NRO_CEDULA = 1004").Scan(&approvedPassword); err != nil {
		t.Fatal(err)
	}
	if approvedPassword != "pending-password" {
		t.Fatalf("approved password = %q, want visible password", approvedPassword)
	}
	approvedLogin := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/login", "",
		`{"nro_cedula":"1004","contrasenha":"pending-password"}`, "")
	if approvedLogin.Code != http.StatusOK {
		t.Fatalf("approved user login status = %d, %s", approvedLogin.Code, approvedLogin.Body.String())
	}
	users := realizarPeticionDePrueba(handler, http.MethodGet, "/api/usuarios", admin.Token, "", "")
	if users.Code != http.StatusOK || strings.Contains(users.Body.String(), "contrasenha") {
		t.Fatalf("user list status = %d, %s", users.Code, users.Body.String())
	}

	create := realizarPeticionDePrueba(handler, http.MethodPost, "/api/usuarios", admin.Token, `{
		"nro_cedula":"1005","nombres":"Usuario","apellidos":"Administrativo",
		"codigo_matricula":"A005","email":"admin-user@example.test",
		"telefono_celular":"099000005","contrasenha":"created-password",
		"role_acceso":"dir_carrera","carrera":"Ing. Informática","activo":1
	}`, "")
	if create.Code != http.StatusCreated || strings.Contains(create.Body.String(), "contrasenha") {
		t.Fatalf("create user status = %d, %s", create.Code, create.Body.String())
	}
	var createdPassword string
	if err := db.QueryRow("SELECT CONTRASENHA FROM USUARIOS WHERE NRO_CEDULA = 1005").Scan(&createdPassword); err != nil {
		t.Fatal(err)
	}
	if createdPassword != "created-password" {
		t.Fatalf("created password = %q, want visible password", createdPassword)
	}
	var created struct {
		ID int `json:"id_usuario"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil || created.ID == 0 {
		t.Fatalf("invalid created user response: %v", err)
	}
	careerAdminLogin := realizarPeticionDePrueba(handler, http.MethodPost, "/api/auth/login", "",
		`{"nro_cedula":"1005","contrasenha":"created-password"}`, "")
	var careerAdmin struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(careerAdminLogin.Body.Bytes(), &careerAdmin); err != nil || careerAdmin.Token == "" {
		t.Fatalf("could not log in dir_carrera: %v", err)
	}
	careerAdminAccess := realizarPeticionDePrueba(handler, http.MethodGet, "/api/usuarios", careerAdmin.Token, "", "")
	if careerAdminAccess.Code != http.StatusOK {
		t.Fatalf("dir_carrera user list status = %d, want 200", careerAdminAccess.Code)
	}
	update := realizarPeticionDePrueba(handler, http.MethodPut, "/api/usuarios/"+numeroComoTextoJSON(int64(created.ID)),
		admin.Token, `{
			"nro_cedula":"1005","nombres":"Usuario Editado","apellidos":"Administrativo",
			"codigo_matricula":"A005","email":"admin-user@example.test",
			"telefono_celular":"099000005","role_acceso":"dir_carrera",
			"carrera":"Ing. Informática","activo":1
		}`, "")
	if update.Code != http.StatusOK || !strings.Contains(update.Body.String(), "Usuario Editado") {
		t.Fatalf("update user status = %d, %s", update.Code, update.Body.String())
	}
	updatePassword := realizarPeticionDePrueba(handler, http.MethodPut, "/api/usuarios/"+numeroComoTextoJSON(int64(created.ID)),
		admin.Token, `{
			"nro_cedula":"1005","nombres":"Usuario Editado","apellidos":"Administrativo",
			"codigo_matricula":"A005","email":"admin-user@example.test",
			"telefono_celular":"099000005","contrasenha":"updated-password",
			"role_acceso":"dir_carrera","carrera":"Ing. Informática","activo":1
		}`, "")
	if updatePassword.Code != http.StatusOK {
		t.Fatalf("update user password status = %d, %s", updatePassword.Code, updatePassword.Body.String())
	}
	if err := db.QueryRow("SELECT CONTRASENHA FROM USUARIOS WHERE ID_USUARIO = ?", created.ID).Scan(&createdPassword); err != nil {
		t.Fatal(err)
	}
	if createdPassword != "updated-password" {
		t.Fatalf("updated password = %q, want visible password", createdPassword)
	}
	activeDelete := realizarPeticionDePrueba(handler, http.MethodDelete, "/api/usuarios/"+numeroComoTextoJSON(int64(created.ID)), admin.Token, "", "")
	if activeDelete.Code != http.StatusConflict {
		t.Fatalf("active user delete status = %d, want 409", activeDelete.Code)
	}
	inactivate := realizarPeticionDePrueba(handler, http.MethodPut, "/api/usuarios/"+numeroComoTextoJSON(int64(created.ID)),
		admin.Token, `{
			"nro_cedula":"1005","nombres":"Usuario Editado","apellidos":"Administrativo",
			"codigo_matricula":"A005","email":"admin-user@example.test",
			"telefono_celular":"099000005","role_acceso":"dir_carrera",
			"carrera":"Ing. Informática","activo":0
		}`, "")
	if inactivate.Code != http.StatusOK {
		t.Fatalf("inactivate user status = %d, %s", inactivate.Code, inactivate.Body.String())
	}
	deleteInactive := realizarPeticionDePrueba(handler, http.MethodDelete, "/api/usuarios/"+numeroComoTextoJSON(int64(created.ID)), admin.Token, "", "")
	if deleteInactive.Code != http.StatusNoContent {
		t.Fatalf("inactive user delete status = %d, %s", deleteInactive.Code, deleteInactive.Body.String())
	}
}

// crearBaseDeDatosDePrueba prepara una base SQLite temporal con datos de ejemplo.
func crearBaseDeDatosDePrueba(t *testing.T) *sql.DB {
	t.Helper()
	db, err := servicios.AbrirBaseDeDatos(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
	schema := []string{
		`CREATE TABLE USUARIOS (
			ID_USUARIO INTEGER PRIMARY KEY, NRO_CEDULA INTEGER NOT NULL, NOMBRES TEXT NOT NULL,
			APELLIDOS TEXT NOT NULL, CODIGO_MATRICULA TEXT NOT NULL, EMAIL TEXT NOT NULL,
			TELEFONO_CELULAR TEXT NOT NULL, CONTRASENHA VARCHAR(60) NOT NULL,
			ROLE_ACCESO TEXT NOT NULL, CARRERA TEXT NOT NULL, FECHA_ALTA DATE NOT NULL, ACTIVO INTEGER NOT NULL
		)`,
		`CREATE TABLE ACTIVIDADES (
			ID_ACTIVIDAD INTEGER PRIMARY KEY, NOMBRE_ACTIVIDAD TEXT NOT NULL, ACTIVO INTEGER NOT NULL
		)`,
		`CREATE TABLE SOLICITUDES_CAES (
			ID_SOLICITUD_CAE INTEGER PRIMARY KEY, FECHA_SOLICITUD DATE NOT NULL, HORA_SOLICITUD TIME NOT NULL,
			ID_ACTIVIDAD INTEGER NOT NULL, ID_USUARIO_SOLICITA INTEGER NOT NULL, ESTADO_SOLICITUD TEXT NOT NULL,
			OBSERVACIONES TEXT, FECHA_APROBACION_O_RECHAZO DATE, ID_USUARIO_APRUEBA_O_RECHAZA INTEGER,
			FOREIGN KEY(ID_ACTIVIDAD) REFERENCES ACTIVIDADES(ID_ACTIVIDAD),
			FOREIGN KEY(ID_USUARIO_SOLICITA) REFERENCES USUARIOS(ID_USUARIO),
			FOREIGN KEY(ID_USUARIO_APRUEBA_O_RECHAZA) REFERENCES USUARIOS(ID_USUARIO)
		)`,
		`CREATE TABLE DETALLE_SOLICITUDES_CAES (
			ID_DETALLE_SOLICITUD_CAE INTEGER PRIMARY KEY, ID_SOLICITUD_CAE INTEGER NOT NULL,
			FECHA_ACTIVIDAD DATE NOT NULL, ACTIVIDAD TEXT NOT NULL, CARGA_HORARIA_EN_MINUTOS INTEGER NOT NULL,
			SUPERVISADO TEXT, ID_USUARIO_SUPERVISA INTEGER,
			FOREIGN KEY(ID_SOLICITUD_CAE) REFERENCES SOLICITUDES_CAES(ID_SOLICITUD_CAE)
		)`,
		`CREATE TABLE DETALLE_DOCUMENT_SOLICITUD_CAES (
			ID_DETALLE_DOC_SOLICITUD_CAE INTEGER PRIMARY KEY, ID_SOLICITUD_CAE INTEGER NOT NULL,
			DOCUMENTO BLOB NOT NULL, TIPO_DOCUMENTO TEXT NOT NULL, OBSERVACIONES TEXT,
			FOREIGN KEY(ID_SOLICITUD_CAE) REFERENCES SOLICITUDES_CAES(ID_SOLICITUD_CAE)
		)`,
	}
	for _, statement := range schema {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	users := []struct {
		id, nationalID                                                 int
		name, surname, studentID, email, phone, password, role, career string
	}{
		{1, 1001, "Estudiante", "Uno", "A001", "student@example.test", "099000001", "student-password", "estudiante", "Informática"},
		{2, 1002, "Estudiante", "Dos", "A002", "other@example.test", "099000002", "other-password", "estudiante", "Informática"},
		{3, 1003, "Revisor", "Uno", "D001", "reviewer@example.test", "099000003", "reviewer-password", "dir_academica", "Informática"},
	}
	for _, user := range users {
		if _, err := db.Exec(`INSERT INTO USUARIOS
			(ID_USUARIO, NRO_CEDULA, NOMBRES, APELLIDOS, CODIGO_MATRICULA, EMAIL,
			 TELEFONO_CELULAR, CONTRASENHA, ROLE_ACCESO, CARRERA, FECHA_ALTA, ACTIVO)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '2026-01-01', 1)`,
			user.id, user.nationalID, user.name, user.surname, user.studentID, user.email,
			user.phone, contrasenaAlmacenadaDePrueba(user.id, user.password), user.role, user.career,
		); err != nil {
			t.Fatal(err)
		}
	}
	actividades := []string{
		"Asignaturas electivas",
		"Cursos o Talleres",
		"Conferencias, congresos y seminarios",
		"Ayudantías",
		"Pasantías extracurriculares",
		"Investigación",
		"Extensión universitaria",
		"Compromiso social",
	}
	for i, nombre := range actividades {
		if _, err := db.Exec("INSERT INTO ACTIVIDADES VALUES (?, ?, 1)", i+1, nombre); err != nil {
			t.Fatal(err)
		}
	}
	if err := servicios.ValidarEsquema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	if err := servicios.AsegurarEsquemaGestionUsuarios(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	if err := servicios.AsegurarEsquemaSolicitudes(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	if err := servicios.AsegurarEsquemaPanelAdministrativo(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	return db
}

// contrasenaAlmacenadaDePrueba genera el formato de contraseña usado por las pruebas.
func contrasenaAlmacenadaDePrueba(userID int, password string) string {
	if userID != 1 {
		return password
	}
	salt := []byte("legacy-salt-1234")
	key, err := pbkdf2.Key(sha256.New, password, salt, 100_000, 32)
	if err != nil {
		panic(err)
	}
	return strings.Join([]string{
		"pbkdf2-sha256",
		"100000",
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	}, "$")
}

// realizarPeticionDePrueba envía una petición HTTP simulada al handler.
func realizarPeticionDePrueba(handler http.Handler, method, path, token, body, origin string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

// numeroComoTextoJSON convierte un ID en texto para usarlo en una ruta de prueba.
func numeroComoTextoJSON(value int64) string {
	return strconv.FormatInt(value, 10)
}

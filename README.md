# Sistema CAE

Trabajo práctico de Lenguaje de Programación 3.

El proyecto tiene un backend en Go y una aplicación web en Angular. Estamos avanzando en su desarrollo por etapas.

## Cómo ejecutar

Se necesitan Go, Node.js y npm.

En una terminal, inicia el backend:

```powershell
cd backend
go run .\cmd\api
```

En otra terminal, inicia el frontend:

```powershell
cd frontend
npm install
npm start
```

Abre <http://localhost:4200> en el navegador.

## Cómo funciona el backend

El backend está hecho en Go y expone una API HTTP en el puerto `8080`. Al iniciarse, abre la base SQLite `backend/data/sistema_cae.db`, revisa las tablas que necesita y prepara la tabla de registros pendientes. La ruta se resuelve desde la carpeta del backend y se registra en forma absoluta. También se puede indicar otra ubicación mediante `DB_PATH`; debe apuntar a un archivo de base de datos existente para evitar crear accidentalmente una base vacía.

El código se organiza de esta manera:

- `backend/cmd/api`: inicia la base de datos y el servidor HTTP.
- `backend/internal/controladores`: define las rutas, valida las peticiones, aplica permisos y devuelve las respuestas.
- `backend/internal/servicios`: contiene operaciones compartidas, como conexión y validación de SQLite y cálculo de créditos CAE.
- `backend/internal/modelos`: define las estructuras de datos que usan las rutas y que se envían como JSON.
- `backend/cmd/asignar-rol`: asigna un rol administrativo a una cuenta activa.
- `frontend/src/app/nucleo`: servicios de autenticación y actualización e interceptor de sesión.
- `frontend/src/app/modulos`: paneles, gestión de usuarios y criterio CAE.
- `frontend/src/app/compartido` y `frontend/src/app/modelos`: componentes, utilidades y modelos compartidos.

Las rutas reciben datos, normalmente en JSON, y responden en JSON. Si ocurre un error, la respuesta incluye un campo `error` con un mensaje. Las operaciones que guardan una solicitud nueva escriben su cabecera y detalle juntos, para evitar que quede guardada solo una parte.

### Qué pasa al iniciar el servidor

1. `cmd/api` lee la configuración de entorno y abre SQLite.
2. Comprueba que las tablas principales que necesita existan y tengan las columnas esperadas.
3. Crea `USUARIOS_PENDIENTES` y sus índices si todavía no existen.
4. Imprime en el log los conteos de usuarios, registros pendientes, solicitudes, detalles, documentos e historial.
5. Construye el enrutador HTTP y comienza a escuchar en el puerto configurado.
6. Si se detiene con Ctrl+C, intenta cerrar las conexiones de forma ordenada.

La comprobación de esquema detecta si la base no es compatible. El inicio prepara las solicitudes de registro pendientes, las columnas de cálculo y reconocimiento de créditos y la tabla de historial CAE; el historial inicial se completa para las solicitudes existentes.

Al abrir la base desde un visor SQLite, usa `backend\data\sistema_cae.db` (o la ruta absoluta que informa el log de inicio), no una ruta `data\sistema_cae.db` relativa a otra carpeta.

### Flujo de registro y solicitud CAE

- **Registro:** el formulario envía los datos de una persona a `/api/auth/register`. La API valida los campos y evita repetir documentos, matrículas o correos. La cuenta queda en `USUARIOS_PENDIENTES`, sin acceso todavía.
- **Revisión del registro:** un usuario con rol administrativo ve las solicitudes pendientes y puede aprobarlas, rechazarlas o reabrir las rechazadas. Al aprobar, se crea la cuenta activa y se actualiza el estado de la solicitud.
- **Solicitud CAE:** el estudiante autenticado envía la actividad, la fecha y las horas. La API valida que la actividad esté activa y guarda la solicitud junto con su detalle en una transacción.
- **Revisión CAE:** el revisor filtra las solicitudes, las pasa a revisión, aprueba o rechaza. Los cambios se guardan junto con su historial; las solicitudes resueltas se pueden reabrir con un motivo y los ajustes de créditos requieren justificación.
- **Documentos:** el archivo se asocia a la solicitud y solo el estudiante propietario o un revisor puede listarlo o descargarlo.

La API devuelve códigos HTTP según el resultado: `200` para consultas o cambios exitosos, `201` cuando crea un registro, `204` cuando la operación termina sin contenido, `400` si los datos no son válidos, `401` si falta o no sirve la sesión, `403` si el rol no tiene permiso, `404` si el recurso no está disponible para ese usuario y `409` si hay un conflicto, como un duplicado o una solicitud ya resuelta.

### Cálculo de créditos CAE

Cada solicitud calcula los créditos según su ID de actividad y trunca el resultado hacia abajo a un decimal. Electivas y ayudantías reconocen las horas semanales; cursos y conferencias usan su tasa oficial por organizador; pasantías, investigación, extensión y compromiso social usan sus tasas específicas. Investigación tiene un máximo de 4 CAE por trabajo. El progreso suma únicamente solicitudes aprobadas usando `CREDITOS_RECONOCIDOS` cuando está definido y, en caso contrario, `CREDITOS_CALCULADOS`. Aplica el tope acumulado de cada actividad y trunca a entero el total final para compararlo con la meta de 20 CAE. Las solicitudes pendientes o en revisión se muestran aparte y no cuentan para cumplir la meta.

### Rutas principales

| Método y ruta | Para qué sirve |
|---|---|
| `GET /api/health` | Comprueba que la API puede acceder a la base de datos. |
| `POST /api/auth/login` | Inicia sesión con documento o correo y contraseña. |
| `POST /api/auth/register` | Envía una solicitud de registro de estudiante para revisión. |
| `GET /api/auth/me` | Devuelve los datos de la sesión actual. |
| `POST /api/auth/logout` | Cierra la sesión actual. |
| `GET /api/usuarios` | Lista las cuentas; requiere un usuario revisor. |
| `POST /api/usuarios` | Crea una cuenta desde la administración. |
| `PUT /api/usuarios/{id}` | Modifica una cuenta. |
| `DELETE /api/usuarios/{id}` | Elimina una cuenta inactiva que no tenga historial asociado. |
| `GET /api/usuarios/pendientes` | Lista solicitudes de registro para revisión. |
| `PATCH /api/usuarios/pendientes/{id}/estado` | Aprueba, rechaza o reabre una solicitud de registro. |
| `GET /api/actividades` | Lista las actividades habilitadas. |
| `GET /api/actividades/reglas` | Devuelve las fórmulas, topes y campos requeridos de las actividades 1 a 8. |
| `GET /api/estudiantes?buscar=texto` | Busca hasta 50 estudiantes activos por nombre, apellido, cédula o matrícula; requiere revisor. |
| `GET /api/progreso` | Consulta el progreso CAE del estudiante autenticado; revisores pueden indicar `?id_usuario=`. |
| `GET /api/solicitudes` | Lista solicitudes propias o todas, según el rol; incluye carrera y quién la cargó. |
| `GET /api/solicitudes?estado=&id_actividad=&carrera=&buscar=&desde=&hasta=&id_usuario=` | Filtra solicitudes para la bandeja administrativa; las fechas se aplican a la fecha de solicitud. |
| `POST /api/solicitudes` | Crea una solicitud CAE con `carrera`; revisores también envían `id_usuario_solicitante` para cargarla a nombre de un estudiante activo. |
| `GET /api/solicitudes/{id}` | Consulta el detalle de una solicitud accesible. |
| `PATCH /api/solicitudes/{id}/estado` | Cambia estado, aprueba o rechaza una solicitud; requiere revisor. |
| `PATCH /api/solicitudes/{id}/decision` | Ruta compatible para decidir una solicitud CAE. |
| `GET /api/solicitudes/{id}/historial` | Consulta el historial de estados de la solicitud. |
| `GET /api/admin/resumen` | Devuelve los contadores administrativos de solicitudes y alumnos. |
| `GET /api/admin/seguimiento?buscar=&carrera=&solo_pendientes=1` | Consulta el avance CAE de alumnos activos. |
| `GET/POST /api/solicitudes/{id}/documentos` | Lista o adjunta documentos a una solicitud. |
| `GET /api/documentos/{id}` | Descarga un documento asociado a una solicitud accesible. |
| `GET /api/documentos/{id}?ver=1` | Devuelve el documento en línea para previsualizarlo. |

El endpoint de estado acepta `PENDIENTE`, `EN_REVISION`, `APROBADO` y `RECHAZADO`. Una reapertura desde un estado resuelto requiere motivo; el rechazo también requiere observación. Si se reconocen créditos distintos a los calculados, se debe agregar la justificación del ajuste. El historial conserva cada transición y su autor.

Las transiciones permitidas son:

| Estado actual | Nuevo estado | Requisito |
|---|---|---|
| `PENDIENTE` | `EN_REVISION` | Revisor |
| `EN_REVISION` | `PENDIENTE` | Revisor |
| `PENDIENTE` o `EN_REVISION` | `APROBADO` | Revisor; sin otra solicitud aprobada duplicada |
| `PENDIENTE` o `EN_REVISION` | `RECHAZADO` | Revisor; observación obligatoria |
| `APROBADO` o `RECHAZADO` | `EN_REVISION` | Revisor; motivo obligatorio de reapertura |
| `APROBADO` | `RECHAZADO` (o viceversa) | No permitido directamente; reabrir primero |

El historial se conserva en `HISTORIAL_SOLICITUDES_CAES`:

| Columna | Uso |
|---|---|
| `ID_HISTORIAL` | Identificador del evento |
| `ID_SOLICITUD_CAE` | Solicitud relacionada |
| `ESTADO_ANTERIOR`, `ESTADO_NUEVO` | Transición registrada |
| `ID_USUARIO` | Persona que hizo el cambio |
| `FECHA_HORA` | Fecha y hora del evento |
| `OBSERVACION` | Motivo, comentario o justificación |

El botón **Criterio CAE**, disponible para usuarios con sesión iniciada, muestra las reglas y topes publicados por la API. Para ver la resolución en PDF, copia el archivo en `frontend/public/docs/resolucion-33-reglamento-cae.pdf`; se abrirá en una pestaña nueva desde el botón **Abrir Resolución**.

Las rutas protegidas reciben el token de sesión en el encabezado `Authorization: Bearer <token>`. Los estudiantes pueden crear y consultar sus propias solicitudes; los roles `dir_academica` y `dir_carrera` pueden revisarlas y administrar usuarios. Los registros públicos no obtienen acceso hasta que un revisor los aprueba.

Los documentos se guardan en la base de datos junto a sus datos de solicitud. El backend acepta archivos de hasta 5 MB; para subir uno se envía un formulario `multipart/form-data` con el campo `documento` y los campos `tipo_documento` y `observaciones`.

## Cómo se conecta con el frontend

Angular realiza peticiones HTTP a `http://localhost:8080/api`. Por ejemplo, sus servicios de autenticación y usuarios llaman a las rutas de la API y envían o reciben datos JSON. El flujo típico es: la pantalla solicita una acción, un servicio Angular envía la petición, el backend valida el cuerpo y el token, consulta o modifica SQLite y devuelve el resultado; Angular usa la respuesta para actualizar la pantalla.

Después de iniciar sesión, el frontend guarda el token recibido y lo envía en el encabezado `Authorization` para las rutas que requieren una sesión. Las sesiones viven en memoria del backend durante 12 horas; por eso, si se reinicia el backend, hay que iniciar sesión de nuevo. El backend permite por defecto el origen `http://localhost:4200`.

Los encabezados de los paneles incluyen **Actualizar**, que vuelve a cargar sus datos; también se actualizan automáticamente cada 30 segundos mientras la pestaña está visible y al volver a ella. La sección actual y las pestañas de los paneles se conservan al recargar la página. Las fechas se muestran como `DD-MM-AAAA`; si el backend se reinicia y la sesión deja de ser válida, el frontend pide iniciar sesión nuevamente.

## Configuración adicional

Se pueden definir estas variables de entorno antes de iniciar el backend:

- `PORT`: puerto HTTP (por defecto, `8080`).
- `DB_PATH`: archivo SQLite (por defecto, `data/sistema_cae.db`, relativo a `backend`).
- `FRONTEND_ORIGIN`: origen permitido para Angular (por defecto, `http://localhost:4200`).

En PowerShell, por ejemplo, se puede cambiar el origen así:

```powershell
$env:FRONTEND_ORIGIN = "http://localhost:4200"
go run .\cmd\api
```

Para asignar un rol administrativo a un usuario existente se puede usar el comando auxiliar desde `backend`:

```powershell
go run .\cmd\asignar-rol -documento NUMERO -rol dir_academica
```

También se puede usar `dir_carrera` como rol. El comando requiere que el documento corresponda a una única cuenta activa.

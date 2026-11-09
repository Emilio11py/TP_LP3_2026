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

El backend está hecho en Go y expone una API HTTP en el puerto `8080`. Al iniciarse, abre la base SQLite `backend/data/sistema_cae.db`, revisa las tablas que necesita y prepara la tabla de registros pendientes. La ruta de la base se interpreta desde la carpeta `backend`, que es donde se ejecuta el comando de inicio.

El código se organiza de esta manera:

- `backend/cmd/api`: inicia la base de datos y el servidor HTTP.
- `backend/internal/handlers`: define las rutas, valida las peticiones, aplica permisos y devuelve las respuestas.
- `backend/internal/services`: contiene operaciones compartidas, como conexión y validación de SQLite y cálculo de créditos CAE.
- `backend/internal/models`: define las estructuras de datos que usan las rutas y que se envían como JSON.

Las rutas reciben datos, normalmente en JSON, y responden en JSON. Si ocurre un error, la respuesta incluye un campo `error` con un mensaje. Las operaciones que guardan una solicitud nueva escriben su cabecera y detalle juntos, para evitar que quede guardada solo una parte.

### Qué pasa al iniciar el servidor

1. `cmd/api` lee la configuración de entorno y abre SQLite.
2. Comprueba que las tablas principales que necesita existan y tengan las columnas esperadas.
3. Crea `USUARIOS_PENDIENTES` y sus índices si todavía no existen.
4. Construye el enrutador HTTP y comienza a escuchar en el puerto configurado.
5. Si se detiene con Ctrl+C, intenta cerrar las conexiones de forma ordenada.

La comprobación de esquema no crea ni modifica las tablas principales: sirve para detectar al inicio si la base no es compatible. La estructura de solicitudes pendientes sí se prepara automáticamente.

### Flujo de registro y solicitud CAE

- **Registro:** el formulario envía los datos de una persona a `/api/auth/register`. La API valida los campos y evita repetir documentos, matrículas o correos. La cuenta queda en `USUARIOS_PENDIENTES`, sin acceso todavía.
- **Revisión del registro:** un usuario con rol administrativo ve las solicitudes pendientes y puede aprobarlas, rechazarlas o reabrir las rechazadas. Al aprobar, se crea la cuenta activa y se actualiza el estado de la solicitud.
- **Solicitud CAE:** el estudiante autenticado envía la actividad, la fecha y las horas. La API valida que la actividad esté activa y guarda la solicitud junto con su detalle en una transacción.
- **Revisión CAE:** el revisor consulta las solicitudes y registra una decisión. Solo se puede decidir una solicitud que aún esté pendiente; si se rechaza, debe incluir una observación.
- **Documentos:** el archivo se asocia a la solicitud y solo el estudiante propietario o un revisor puede listarlo o descargarlo.

La API devuelve códigos HTTP según el resultado: `200` para consultas o cambios exitosos, `201` cuando crea un registro, `204` cuando la operación termina sin contenido, `400` si los datos no son válidos, `401` si falta o no sirve la sesión, `403` si el rol no tiene permiso, `404` si el recurso no está disponible para ese usuario y `409` si hay un conflicto, como un duplicado o una solicitud ya resuelta.

La función `CalcularCreditos` contiene reglas para cursos, conferencias, investigación y extensión. Es una utilidad del backend; la creación actual de solicitudes guarda horas y actividad, pero no calcula ni persiste automáticamente los créditos.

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
| `GET /api/solicitudes` | Lista solicitudes propias o todas, según el rol. |
| `POST /api/solicitudes` | Crea una solicitud CAE de estudiante. |
| `GET /api/solicitudes/{id}` | Consulta el detalle de una solicitud accesible. |
| `PATCH /api/solicitudes/{id}/decision` | Aprueba o rechaza una solicitud CAE; requiere revisor. |
| `GET/POST /api/solicitudes/{id}/documentos` | Lista o adjunta documentos a una solicitud. |
| `GET /api/documentos/{id}` | Descarga un documento asociado a una solicitud accesible. |

Las rutas protegidas reciben el token de sesión en el encabezado `Authorization: Bearer <token>`. Los estudiantes pueden crear y consultar sus propias solicitudes; los roles `dir_academica` y `dir_carrera` pueden revisarlas y administrar usuarios. Los registros públicos no obtienen acceso hasta que un revisor los aprueba.

Los documentos se guardan en la base de datos junto a sus datos de solicitud. El backend acepta archivos de hasta 5 MB; para subir uno se envía un formulario `multipart/form-data` con el campo `documento` y los campos `tipo_documento` y `observaciones`.

## Cómo se conecta con el frontend

Angular realiza peticiones HTTP a `http://localhost:8080/api`. Por ejemplo, sus servicios de autenticación y usuarios llaman a las rutas de la API y envían o reciben datos JSON. El flujo típico es: la pantalla solicita una acción, un servicio Angular envía la petición, el backend valida el cuerpo y el token, consulta o modifica SQLite y devuelve el resultado; Angular usa la respuesta para actualizar la pantalla.

Después de iniciar sesión, el frontend guarda el token recibido y lo envía en el encabezado `Authorization` para las rutas que requieren una sesión. Las sesiones viven en memoria del backend durante 12 horas; por eso, si se reinicia el backend, hay que iniciar sesión de nuevo. El backend permite por defecto el origen `http://localhost:4200`.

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
go run .\cmd\set-role -documento NUMERO -rol dir_academica
```

También se puede usar `dir_carrera` como rol. El comando requiere que el documento corresponda a una única cuenta activa.

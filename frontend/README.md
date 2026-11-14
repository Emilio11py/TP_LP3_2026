# Frontend del Sistema CAE

Aplicación web de Angular para iniciar sesión, consultar el progreso CAE y gestionar las solicitudes propias del estudiante.

## Requisitos

- Node.js y npm
- API Go del proyecto ejecutándose en `http://localhost:8080`

## Ejecutar

Desde esta carpeta:

```powershell
npm install
npm start
```

Abre `http://localhost:4200`. El inicio de sesión usa el número de documento y la contraseña de una cuenta activa en la base de datos de la API.

El panel del estudiante muestra el progreso de las ocho actividades reconocibles, permite enviar solicitudes con un comprobante opcional y consultar su estado y detalle. La revisión de solicitudes y el panel administrativo se implementarán en una etapa posterior.

## Validar

```powershell
npm test
npm run build
```

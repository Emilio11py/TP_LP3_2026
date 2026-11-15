// Archivo sesion.interceptor.ts
// Agrega el token y maneja respuestas 401 de la API.
import { HttpErrorResponse, HttpInterceptorFn } from '@angular/common/http';
import { inject } from '@angular/core';
import { catchError, throwError } from 'rxjs';
import { API_URL, AutenticacionService } from './autenticacion.service';

/**
 * Agrega el token Bearer a cada llamada API y limpia la sesion cuando el backend responde 401.
 * Esto evita que la app quede en un estado autenticado aunque la cookie o token ya no sea valido.
 */
export const sesionInterceptor: HttpInterceptorFn = (request, next) => {
  const auth = inject(AutenticacionService);
  return next(request).pipe(
    catchError((error: unknown) => {
      if (
        error instanceof HttpErrorResponse &&
        error.status === 401 &&
        request.url.startsWith(API_URL) &&
        !request.url.endsWith('/auth/login') &&
        !request.url.endsWith('/auth/register')
      ) {
        auth.marcarSesionExpirada();
      }
      return throwError(() => error);
    }),
  );
};

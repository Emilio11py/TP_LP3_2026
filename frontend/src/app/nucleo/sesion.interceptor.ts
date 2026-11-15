import { HttpErrorResponse, HttpInterceptorFn } from '@angular/common/http';
import { inject } from '@angular/core';
import { catchError, throwError } from 'rxjs';
import { API_URL, AutenticacionService } from './autenticacion.service';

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

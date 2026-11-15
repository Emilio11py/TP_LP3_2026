// Archivo actualizacion.service.ts
// Centraliza la actualizacion manual y automatica de los paneles.
import { Injectable, signal } from '@angular/core';
import { Subject, Subscription, timer } from 'rxjs';

@Injectable({ providedIn: 'root' })
/**
 * Centraliza la actualizacion manual y automatica de los paneles del sistema.
 * Un solo disparo refresca todos los bloques vinculados sin duplicar llamadas a la API.
 */
export class ActualizacionService {
  readonly actualizar$ = new Subject<boolean>();
  readonly actualizando = signal(false);
  readonly actualizado = signal(false);

  private emitiendo = false;
  private enCurso = false;
  private silenciosaEnCurso = false;
  private pendientes = 0;
  private temporizadorMensaje?: Subscription;

  actualizarTodo(silenciosa = false): void {
    if (this.enCurso) {
      return;
    }
    this.enCurso = true;
    this.silenciosaEnCurso = silenciosa;
    this.pendientes = 0;
    this.actualizado.set(false);
    this.actualizando.set(!silenciosa);
    this.temporizadorMensaje?.unsubscribe();
    this.emitiendo = true;
    this.actualizar$.next(silenciosa);
    this.emitiendo = false;
    this.comprobarFinalizacion(silenciosa);
  }

  registrarCarga(): () => void {
    if (!this.emitiendo) {
      return () => undefined;
    }
    this.pendientes++;
    let finalizada = false;
    return () => {
      if (finalizada) {
        return;
      }
      finalizada = true;
      this.pendientes--;
      if (!this.emitiendo && this.pendientes === 0) {
        this.comprobarFinalizacion(this.silenciosaEnCurso);
      }
    };
  }

  private comprobarFinalizacion(silenciosa: boolean): void {
    if (this.pendientes !== 0) {
      return;
    }
    this.enCurso = false;
    this.actualizando.set(false);
    if (silenciosa) {
      return;
    }
    this.actualizado.set(true);
    this.temporizadorMensaje = timer(3000).subscribe(() => this.actualizado.set(false));
  }
}

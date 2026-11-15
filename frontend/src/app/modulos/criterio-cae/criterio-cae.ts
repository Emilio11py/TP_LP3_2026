// Archivo criterio-cae.ts
// Muestra la normativa y la resolucion de creditos CAE como modal.
import {
  ChangeDetectorRef,
  Component,
  DestroyRef,
  ElementRef,
  HostListener,
  OnInit,
  ViewChild,
  inject,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { TimeoutError, finalize, timeout } from 'rxjs';
import { ActualizacionService } from '../../nucleo/actualizacion.service';
import { ReglaActividad } from '../panel-estudiante/modelos/solicitud';
import { SolicitudesService } from '../panel-estudiante/solicitudes.service';

@Component({
  selector: 'app-criterio-cae',
  styleUrl: './criterio-cae.css',
  templateUrl: './criterio-cae.html',
})
/**
 * Modal de reglas CAE que explica la normativa y las condiciones de cada actividad.
 * Sirve como referencia visual para que el estudiante entienda los topes y los calculos aplicados.
 */
export class CriterioCAE implements OnInit {
  private readonly solicitudesService = inject(SolicitudesService);
  private readonly actualizacion = inject(ActualizacionService);
  private readonly changeDetector = inject(ChangeDetectorRef);
  private readonly destroyRef = inject(DestroyRef);

  @ViewChild('modal') private modal?: ElementRef<HTMLElement>;
  @ViewChild('botonAbrir') private botonAbrir?: ElementRef<HTMLButtonElement>;
  private elementoEnfocadoAntesDelModal: HTMLElement | null = null;

  protected abierto = false;
  protected cargando = false;
  protected error = '';
  protected reglas: ReglaActividad[] = [];

  ngOnInit(): void {
    this.destroyRef.onDestroy(() => document.body.classList.remove('modal-open'));
    this.actualizacion.actualizar$
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe((silenciosa) => {
        const finalizar = this.actualizacion.registrarCarga();
        this.cargarReglas(finalizar, silenciosa);
      });
  }

  protected abrir(): void {
    if (!this.abierto) {
      this.elementoEnfocadoAntesDelModal = document.activeElement as HTMLElement;
    }
    this.abierto = true;
    document.body.classList.add('modal-open');
    setTimeout(() => this.modal?.nativeElement.focus());
    if (this.reglas.length === 0 && !this.cargando) {
      this.cargarReglas();
    }
  }

  protected cerrar(): void {
    this.abierto = false;
    document.body.classList.remove('modal-open');
    const elemento = this.elementoEnfocadoAntesDelModal ?? this.botonAbrir?.nativeElement;
    setTimeout(() => elemento?.focus());
  }

  protected abrirResolucion(): void {
    window.open('/docs/resolucion-33-reglamento-cae.pdf', '_blank', 'noopener');
  }

  protected horasPorCAE(regla: ReglaActividad): string {
    if (regla.id_actividad === 1) {
      return '1 CAE por hora semanal (16 h en un semestre de 16 semanas)';
    }
    if (regla.id_actividad === 3) {
      const tasas = regla.tasas_conferencia ?? {};
      return `${tasas['FCYT'] ?? '—'} h (FCYT) · ${tasas['UC_OTRAS'] ?? '—'} h (otras facultades UC) · ${tasas['EXTERNO'] ?? '—'} h (externos)`;
    }
    if (regla.id_actividad === 4) {
      return 'Horas aprobadas ÷ semanas del semestre';
    }
    return `${regla.horas_por_credito} h`;
  }

  protected maximoCAE(regla: ReglaActividad): string {
    return regla.id_actividad === 6 && regla.tope_por_solicitud
      ? `${regla.tope_acumulado} (máx. ${regla.tope_por_solicitud} por trabajo)`
      : String(regla.tope_acumulado);
  }

  @HostListener('document:keydown', ['$event'])
  protected manejarTeclado(evento: KeyboardEvent): void {
    if (this.abierto && evento.key === 'Escape') {
      this.cerrar();
      return;
    }
    if (!this.abierto || evento.key !== 'Tab' || !this.modal) {
      return;
    }
    const controles = Array.from(
      this.modal.nativeElement.querySelectorAll<HTMLElement>(
        'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
      ),
    );
    if (controles.length === 0) {
      evento.preventDefault();
      this.modal.nativeElement.focus();
      return;
    }
    if (
      evento.shiftKey &&
      (document.activeElement === controles[0] || document.activeElement === this.modal.nativeElement)
    ) {
      evento.preventDefault();
      controles[controles.length - 1].focus();
    } else if (
      !evento.shiftKey &&
      (document.activeElement === controles[controles.length - 1] ||
        document.activeElement === this.modal.nativeElement)
    ) {
      evento.preventDefault();
      controles[0].focus();
    }
  }

  private cargarReglas(alFinalizar?: () => void, silenciosa = false): void {
    if (!silenciosa) {
      this.cargando = true;
    }
    this.error = '';
    this.solicitudesService
      .reglas()
      .pipe(
        timeout({ first: 15000 }),
        finalize(() => {
          if (!silenciosa) {
            this.cargando = false;
          }
          this.changeDetector.markForCheck();
          alFinalizar?.();
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: (reglas) => {
          this.reglas = reglas.filter((regla) => regla.id_actividad >= 1 && regla.id_actividad <= 8);
          this.changeDetector.markForCheck();
        },
        error: (error: { error?: { error?: string } }) => {
          this.error =
            error instanceof TimeoutError
              ? 'El servidor tardó demasiado en responder. Comprueba que el backend esté activo.'
              : (error.error?.error ?? 'No se pudieron cargar los criterios CAE.');
          this.changeDetector.markForCheck();
        },
      });
  }
}

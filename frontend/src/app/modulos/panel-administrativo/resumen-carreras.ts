// Archivo resumen-carreras.ts
// AÑADIDO PARA EXAMEN FINAL 1
// Muestra totales y tabla de cumplimiento por carrera.
import { ChangeDetectorRef, Component, DestroyRef, OnInit, inject } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { finalize, timeout } from 'rxjs';
import { ActualizacionService } from '../../nucleo/actualizacion.service';
import { ResumenCarreras } from './modelos/resumen-carreras';
import { ResumenCarrerasService } from './resumen-carreras.service';

@Component({
  selector: 'app-resumen-carreras',
  standalone: true,
  imports: [FormsModule],
  templateUrl: './resumen-carreras.html',
  styleUrl: './resumen-carreras.css',
})
export class ResumenCarrerasComponent implements OnInit {
  private readonly servicio = inject(ResumenCarrerasService);
  private readonly actualizacion = inject(ActualizacionService);
  private readonly changeDetector = inject(ChangeDetectorRef);
  private readonly destroyRef = inject(DestroyRef);

  protected datos: ResumenCarreras | null = null;
  protected carrerasDisponibles: string[] = [];
  protected filtroCarrera = '';
  protected cargando = false;
  protected error = '';

  ngOnInit(): void {
    this.actualizacion.actualizar$
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe((silenciosa) => this.cargar(this.filtroCarrera, silenciosa));
    this.cargar();
  }

  protected alCambiarFiltro(): void {
    this.cargar(this.filtroCarrera);
  }

  protected numeroParaguayo(valor: number): string {
    return valor.toLocaleString('es-PY', {
      minimumFractionDigits: Number.isInteger(valor) ? 0 : 1,
      maximumFractionDigits: 1,
    });
  }

  private cargar(carrera = '', silenciosa = false): void {
    if (!silenciosa) {
      this.cargando = true;
    }
    this.error = '';
    const finalizar = this.actualizacion.registrarCarga();
    this.servicio.obtener(carrera)
      .pipe(timeout({ first: 15000 }), takeUntilDestroyed(this.destroyRef), finalize(() => {
        this.cargando = false;
        finalizar();
      }))
      .subscribe({
        next: (datos) => {
          this.datos = datos;
          if (!carrera) {
            this.carrerasDisponibles = datos.carreras.map((item) => item.carrera);
          }
          this.changeDetector.markForCheck();
        },
        error: () => {
          this.error = 'No se pudo cargar el resumen por carrera.';
          this.changeDetector.markForCheck();
        },
      });
  }
}

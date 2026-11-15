// Archivo progreso-cae.ts
// Muestra el resumen de progreso y la distribucion por actividad.
import { Component, Input } from '@angular/core';
import { FechaPyPipe } from '../fecha-py.pipe';
import {
  ProgresoCAE,
  ReglaActividad,
  SolicitudCAE,
} from '../../modulos/panel-estudiante/modelos/solicitud';

@Component({
  imports: [FechaPyPipe],
  selector: 'app-progreso-cae',
  styleUrl: './progreso-cae.css',
  templateUrl: './progreso-cae.html',
})
export class ProgresoCAEView {
  @Input({ required: true }) progreso!: ProgresoCAE;
  @Input() reglas: ReglaActividad[] = [];
  @Input() solicitudes: SolicitudCAE[] = [];
  @Input() cargandoSolicitudes = false;
  @Input() errorSolicitudes = '';

  protected get aprobadas(): SolicitudCAE[] {
    return this.solicitudes
      .filter((solicitud) => solicitud.estado_solicitud === 'APROBADO')
      .slice()
      .sort((a, b) => this.fechaOrden(a).localeCompare(this.fechaOrden(b)) ||
        a.id_solicitud_cae - b.id_solicitud_cae);
  }

  protected get totalHistorial(): number {
    return this.aprobadas.reduce((total, solicitud) => total + this.creditosReconocidos(solicitud), 0);
  }

  protected get porcentajeProgreso(): number {
    return Math.min(100, this.progreso.porcentaje);
  }

  protected pendientes(): number {
    return this.progreso.solicitudes.pendientes + this.progreso.solicitudes.en_revision;
  }

  protected creditosReconocidos(solicitud: SolicitudCAE): number {
    if (solicitud.creditos_reconocidos != null) {
      return solicitud.creditos_reconocidos;
    }
    const tope = this.reglas.find((regla) => regla.id_actividad === solicitud.id_actividad)?.tope_acumulado ?? Infinity;
    let computados = 0;
    for (const aprobada of this.aprobadas.filter((item) => item.id_actividad === solicitud.id_actividad)) {
      const reconocidos = Math.min(aprobada.creditos_calculados, Math.max(0, tope - computados));
      if (aprobada.id_solicitud_cae === solicitud.id_solicitud_cae) {
        return reconocidos;
      }
      computados += reconocidos;
    }
    return solicitud.creditos_calculados;
  }

  protected actividad(id: number) {
    return this.progreso.por_actividad.find((item) => item.id_actividad === id) ?? {
      id_actividad: id,
      nombre: '',
      aprobado: 0,
      tope: 0,
      computable: 0,
      pendiente: 0,
      cantidad_solicitudes: 0,
    };
  }

  protected porcentajeActividad(id: number): number {
    const avance = this.actividad(id);
    return avance.tope > 0 ? Math.min(100, Math.round((avance.computable / avance.tope) * 100)) : 0;
  }

  protected formatear(valor: number): string {
    return valor.toLocaleString('es-PY', { maximumFractionDigits: 1 });
  }

  protected formatearConUnDecimal(valor: number): string {
    return valor.toLocaleString('es-PY', { minimumFractionDigits: 1, maximumFractionDigits: 1 });
  }

  protected formatearTotal(valor: number): string {
    return Math.trunc(valor).toLocaleString('es-PY');
  }

  protected nombreActividad(id: number): string {
    return this.reglas.find((regla) => regla.id_actividad === id)?.nombre ?? `Actividad ${id}`;
  }

  protected horas(solicitud: SolicitudCAE): number {
    return solicitud.id_actividad === 1 || solicitud.id_actividad === 4
      ? solicitud.horas_semanales * solicitud.semanas
      : solicitud.carga_horaria_en_minutos / 60;
  }

  private fechaOrden(solicitud: SolicitudCAE): string {
    return solicitud.fecha_aprobacion_o_rechazo || solicitud.fecha_solicitud;
  }
}

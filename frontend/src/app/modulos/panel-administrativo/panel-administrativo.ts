// Archivo panel-administrativo.ts
// Presenta la bandeja de solicitudes y el seguimiento administrativo.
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
import { FormsModule } from '@angular/forms';
import { HttpErrorResponse } from '@angular/common/http';
import { Subject, TimeoutError, debounceTime, distinctUntilChanged, finalize, timeout } from 'rxjs';
import { ActualizacionService } from '../../nucleo/actualizacion.service';
import { truncarUnDecimal } from '../../compartido/creditos';
import { FechaPyPipe } from '../../compartido/fecha-py.pipe';
import { ProgresoCAEView } from '../../compartido/progreso-cae/progreso-cae';
import { nombreRol } from '../../compartido/rol';
import {
  HistorialSolicitud,
  ProgresoCAE,
  ReglaActividad,
  SolicitudCAE,
} from '../panel-estudiante/modelos/solicitud';
import { SolicitudesService } from '../panel-estudiante/solicitudes.service';
import { AdministracionService } from './administracion.service';
import {
  EstadoFiltro,
  FiltrosSolicitudes,
  ResumenAdministrativo,
  SeguimientoAlumno,
} from './modelos/administracion';
// AÑADIDO PARA EXAMEN FINAL 1 - inicio
import { ResumenCarrerasComponent } from './resumen-carreras';
// AÑADIDO PARA EXAMEN FINAL 1 - fin

// AÑADIDO PARA EXAMEN FINAL 1 - inicio
type PestanaAdmin = 'bandeja' | 'seguimiento' | 'resumen-carreras';
// AÑADIDO PARA EXAMEN FINAL 1 - fin
type AccionFormulario = 'aprobar' | 'rechazar' | 'reabrir' | '';

@Component({
  // AÑADIDO PARA EXAMEN FINAL 1 - inicio
  imports: [FechaPyPipe, ProgresoCAEView, FormsModule, ResumenCarrerasComponent],
  // AÑADIDO PARA EXAMEN FINAL 1 - fin
  selector: 'app-panel-administrativo',
  styleUrl: './panel-administrativo.css',
  templateUrl: './panel-administrativo.html',
})
/**
 * Bandeja de administracion que revisa solicitudes, muestra seguimiento y permite decidir estados.
 * El modal de revision usa la misma logica de negocio que el backend para evitar inconsistencias.
 */
export class PanelAdministrativo implements OnInit {
  private readonly admin = inject(AdministracionService);
  private readonly solicitudesService = inject(SolicitudesService);
  private readonly actualizacion = inject(ActualizacionService);
  private readonly changeDetector = inject(ChangeDetectorRef);
  private readonly destroyRef = inject(DestroyRef);
  private readonly busquedaSolicitudes$ = new Subject<string>();
  private readonly busquedaSeguimiento$ = new Subject<string>();
  private elementoEnfocadoAntesDelModal: HTMLElement | null = null;

  @ViewChild('modal') private modal?: ElementRef<HTMLElement>;

  // AÑADIDO PARA EXAMEN FINAL 1 - inicio
  protected pestana: PestanaAdmin =
    sessionStorage.getItem('sistema-cae-admin-tab') === 'seguimiento'
      ? 'seguimiento'
      : sessionStorage.getItem('sistema-cae-admin-tab') === 'resumen-carreras'
        ? 'resumen-carreras'
        : 'bandeja';
  // AÑADIDO PARA EXAMEN FINAL 1 - fin
  protected readonly actividades = Array.from({ length: 8 }, (_, index) => index + 1);
  protected readonly carreras = ['Ing. Informática', 'Ing. Química', 'Ing. Industrial'];
  protected filtros: FiltrosSolicitudes = {
    buscar: '',
    estado: 'PENDIENTE,EN_REVISION',
    id_actividad: '',
    carrera: '',
    desde: '',
    hasta: '',
  };
  protected busquedaSeguimiento = '';
  protected carreraSeguimiento = '';
  protected soloPendientes = false;
  protected resumen: ResumenAdministrativo | null = null;
  protected solicitudes: SolicitudCAE[] = [];
  protected seguimiento: SeguimientoAlumno[] = [];
  protected reglas: ReglaActividad[] = [];
  protected solicitud: SolicitudCAE | null = null;
  protected progresoSeleccionado: ProgresoCAE | null = null;
  protected alumnoDetalle: SeguimientoAlumno | null = null;
  protected progresoAlumno: ProgresoCAE | null = null;
  protected solicitudesAlumno: SolicitudCAE[] = [];
  protected historial: HistorialSolicitud[] = [];
  protected documentos: Array<{ id_documento: number; tipo_documento: string; observaciones: string }> = [];
  protected pestanaModalAlumno = false;
  protected modalAbierto = false;
  protected cargandoResumen = false;
  protected cargandoSolicitudes = false;
  protected cargandoSeguimiento = false;
  protected cargandoReglas = false;
  protected cargandoDetalle = false;
  protected enviando = false;
  protected cargandoDocumento = 0;
  protected errorResumen = '';
  protected errorSolicitudes = '';
  protected errorSeguimiento = '';
  protected errorReglas = '';
  protected errorDetalle = '';
  protected errorProgresoModal = '';
  protected errorDocumentos = '';
  protected errorHistorial = '';
  protected errorAdjunto = '';
  protected errorAccion = '';
  protected accionFormulario: AccionFormulario = '';
  protected motivo = '';
  protected observacionAprobacion = '';
  protected creditosAprobacion = '';
  protected justificacionAjuste = '';
  protected mensajeExito = '';
  protected avisoSiguiente = '';

  ngOnInit(): void {
    this.destroyRef.onDestroy(() => document.body.classList.remove('modal-open'));
    this.busquedaSolicitudes$
      .pipe(debounceTime(300), distinctUntilChanged(), takeUntilDestroyed(this.destroyRef))
      .subscribe(() => this.cargarSolicitudes());
    this.busquedaSeguimiento$
      .pipe(debounceTime(300), distinctUntilChanged(), takeUntilDestroyed(this.destroyRef))
      .subscribe(() => this.cargarSeguimiento());
    this.actualizacion.actualizar$
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe((silenciosa) => {
        const finalizar = this.actualizacion.registrarCarga();
        this.refrescarTodo(finalizar, silenciosa);
      });
    this.cargarResumen();
    this.cargarSolicitudes();
    this.cargarSeguimiento();
    this.cargarReglas();
  }

  protected actualizarTodo(): void {
    this.actualizacion.actualizarTodo();
  }

  protected get servicioActualizacion(): ActualizacionService {
    return this.actualizacion;
  }

  protected alCambiarBusquedaSolicitudes(): void {
    this.busquedaSolicitudes$.next(this.filtros.buscar);
  }

  protected alCambiarBusquedaSeguimiento(): void {
    this.busquedaSeguimiento$.next(this.busquedaSeguimiento);
  }

  protected cargarAlCambiarFiltro(): void {
    this.cargarSolicitudes();
  }

  protected limpiarFiltros(): void {
    this.filtros = {
      buscar: '',
      estado: '',
      id_actividad: '',
      carrera: '',
      desde: '',
      hasta: '',
    };
    this.cargarSolicitudes();
  }

  protected filtrarEstado(estado: EstadoFiltro): void {
    this.pestana = 'bandeja';
    this.filtros.estado = estado;
    this.cargarSolicitudes();
  }

  protected abrirSolicitud(fila: SolicitudCAE): void {
    this.elementoEnfocadoAntesDelModal =
      document.activeElement instanceof HTMLElement ? document.activeElement : null;
    this.modalAbierto = true;
    this.pestanaModalAlumno = false;
    this.accionFormulario = '';
    this.mensajeExito = '';
    this.avisoSiguiente = '';
    this.errorDetalle = '';
    this.errorAccion = '';
    this.solicitud = fila;
    this.cargandoDetalle = true;
    document.body.classList.add('modal-open');
    queueMicrotask(() => this.modal?.nativeElement.focus());
    this.admin.detalle(fila.id_solicitud_cae)
      .pipe(timeout({ first: 15000 }), takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (detalle) => {
          this.solicitud = detalle;
          this.cargarDatosDetalle(detalle);
          this.changeDetector.markForCheck();
        },
        error: (error: unknown) => {
          this.errorDetalle = this.mensajeDeError(error, 'No se pudo cargar el detalle de la solicitud.');
          this.cargandoDetalle = false;
          this.changeDetector.markForCheck();
        },
      });
  }

  protected abrirDetalleAlumno(alumno: SeguimientoAlumno): void {
    this.elementoEnfocadoAntesDelModal =
      document.activeElement instanceof HTMLElement ? document.activeElement : null;
    this.alumnoDetalle = alumno;
    this.pestanaModalAlumno = true;
    this.modalAbierto = true;
    document.body.classList.add('modal-open');
    queueMicrotask(() => this.modal?.nativeElement.focus());
    this.cargarDatosAlumno(alumno);
  }

  private cargarDatosAlumno(alumno: SeguimientoAlumno, alFinalizar?: () => void): void {
    this.progresoAlumno = null;
    this.solicitudesAlumno = [];
    this.cargandoDetalle = true;
    this.errorDetalle = '';
    let pendientes = 2;
    const terminar = (): void => {
      pendientes--;
      if (pendientes === 0) {
        this.cargandoDetalle = false;
        this.changeDetector.markForCheck();
        alFinalizar?.();
      }
    };
    this.admin.progreso(alumno.id_usuario)
      .pipe(timeout({ first: 15000 }), finalize(terminar), takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (progreso) => (this.progresoAlumno = progreso),
        error: (error: unknown) => (this.errorDetalle = this.mensajeDeError(error, 'No se pudo cargar el progreso.')),
      });
    this.admin.solicitudesFiltradas({ id_usuario: String(alumno.id_usuario) })
      .pipe(timeout({ first: 15000 }), finalize(terminar), takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (solicitudes) => (this.solicitudesAlumno = solicitudes),
        error: (error: unknown) => (this.errorDetalle = this.mensajeDeError(error, 'No se pudieron cargar las solicitudes.')),
      });
  }

  protected abrirDesdeAlumno(solicitud: SolicitudCAE): void {
    this.cerrarModal();
    queueMicrotask(() => this.abrirSolicitud(solicitud));
  }

  protected cerrarModal(): void {
    this.modalAbierto = false;
    this.solicitud = null;
    this.alumnoDetalle = null;
    this.pestanaModalAlumno = false;
    document.body.classList.remove('modal-open');
    queueMicrotask(() => this.elementoEnfocadoAntesDelModal?.focus());
  }

  protected seleccionarAccion(accion: AccionFormulario): void {
    this.errorAccion = '';
    this.motivo = '';
    this.observacionAprobacion = '';
    this.justificacionAjuste = '';
    this.accionFormulario = accion;
    if (accion === 'aprobar' && this.solicitud) {
      this.creditosAprobacion = String(this.solicitud.creditos_calculados ?? 0);
    }
  }

  protected cancelarAccion(): void {
    this.accionFormulario = '';
    this.errorAccion = '';
  }

  protected confirmarAccion(): void {
    if (!this.solicitud || this.enviando || !this.accionFormulario) {
      return;
    }
    const cambio: {
      estado: string;
      observaciones?: string;
      creditos_reconocidos?: number;
      justificacion_ajuste?: string;
    } = { estado: '' };
    if (this.accionFormulario === 'aprobar') {
      const entradaCreditos = Number(this.creditosAprobacion);
      if (!Number.isFinite(entradaCreditos) || entradaCreditos < 0) {
        this.errorAccion = 'Ingresa una cantidad válida de créditos.';
        return;
      }
      const creditos = truncarUnDecimal(entradaCreditos);
      if (creditos !== this.solicitud.creditos_calculados && !this.justificacionAjuste.trim()) {
        this.errorAccion = 'La justificación del ajuste de créditos es obligatoria.';
        return;
      }
      cambio.estado = 'APROBADO';
      cambio.observaciones = this.observacionAprobacion.trim();
      cambio.creditos_reconocidos = creditos;
      cambio.justificacion_ajuste = this.justificacionAjuste.trim();
    } else if (this.accionFormulario === 'rechazar') {
      if (!this.motivo.trim()) {
        this.errorAccion = 'El motivo del rechazo es obligatorio.';
        return;
      }
      cambio.estado = 'RECHAZADO';
      cambio.observaciones = this.motivo.trim();
    } else if (this.accionFormulario === 'reabrir') {
      if (!this.motivo.trim()) {
        this.errorAccion = 'El motivo de la reapertura es obligatorio.';
        return;
      }
      cambio.estado = 'EN_REVISION';
      cambio.observaciones = this.motivo.trim();
    }
    this.enviarCambio(cambio);
  }

  protected cambiarEstadoDirecto(estado: string): void {
    if (!this.solicitud || this.enviando) {
      return;
    }
    this.enviarCambio({ estado });
  }

  protected verDocumento(id: number, ver: boolean): void {
    if (this.cargandoDocumento !== 0) {
      return;
    }
    this.cargandoDocumento = id;
    const pestaña = ver ? window.open('', '_blank') : null;
    if (pestaña) {
      pestaña.opener = null;
    }
    this.admin.documento(id, ver)
      .pipe(timeout({ first: 15000 }), finalize(() => {
        this.cargandoDocumento = 0;
        this.changeDetector.markForCheck();
      }), takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (blob) => {
          const url = URL.createObjectURL(blob);
          if (ver && pestaña) {
            pestaña.location.href = url;
          } else if (ver) {
            URL.revokeObjectURL(url);
            this.errorAdjunto = 'El navegador bloqueó la pestaña del comprobante.';
            return;
          } else {
            const enlace = document.createElement('a');
            enlace.href = url;
            enlace.download = `comprobante-${id}`;
            enlace.click();
          }
          window.setTimeout(() => URL.revokeObjectURL(url), 60000);
        },
        error: (error: unknown) => {
          pestaña?.close();
          this.errorAdjunto = this.mensajeDeError(error, 'No se pudo abrir o descargar el comprobante.');
        },
      });
  }

  protected siguientePendiente(): void {
    if (!this.solicitud) {
      return;
    }
    const siguiente = this.solicitudes.find(
      (item) =>
        item.id_solicitud_cae !== this.solicitud?.id_solicitud_cae &&
        ['PENDIENTE', 'EN_REVISION'].includes(item.estado_solicitud),
    );
    if (!siguiente) {
      this.avisoSiguiente = 'No quedan solicitudes pendientes';
      return;
    }
    this.mensajeExito = '';
    this.avisoSiguiente = '';
    this.abrirSolicitud(siguiente);
  }

  protected cambiarPestana(pestana: PestanaAdmin): void {
    this.pestana = pestana;
    sessionStorage.setItem('sistema-cae-admin-tab', pestana);
  }

  protected claseEstado(estado: string): string {
    return estado.toLowerCase().replace('_', '-');
  }

  protected nombreEstado(estado: string): string {
    switch (estado) {
      case 'PENDIENTE': return 'Pendiente';
      case 'EN_REVISION': return 'En revisión';
      case 'APROBADO': return 'Aprobada';
      case 'RECHAZADO': return 'Rechazada';
      default: return estado;
    }
  }

  protected rol(rol: string): string {
    return nombreRol(rol);
  }

  protected nombreActividad(id: number): string {
    return this.reglas.find((regla) => regla.id_actividad === id)?.nombre ?? `Actividad ${id}`;
  }

  protected horas(solicitud: SolicitudCAE): string {
    if (solicitud.horas_semanales > 0) {
      return `${solicitud.semanas} sem. × ${this.numero(solicitud.horas_semanales)} h`;
    }
    const horas = solicitud.carga_horaria_en_minutos / 60;
    return `${this.numero(horas)} h`;
  }

  protected numero(valor: number | null | undefined): string {
    return Number(valor ?? 0).toLocaleString('es-PY', { maximumFractionDigits: 1 });
  }

  protected reconocido(solicitud: SolicitudCAE): number {
    return solicitud.creditos_reconocidos ?? solicitud.creditos_calculados;
  }

  protected nombreCompleto(solicitud: SolicitudCAE): string {
    return solicitud.solicitante_nombre || 'Alumno';
  }

  protected progresoPorcentaje(progreso: ProgresoCAE | null): number {
    return progreso?.porcentaje ?? 0;
  }

  protected creditoActividad(id: number): number {
    return this.progresoSeleccionado?.por_actividad.find((item) => item.id_actividad === id)?.computable ?? 0;
  }

  protected topeActividad(id: number): number {
    return this.reglas.find((regla) => regla.id_actividad === id)?.tope_acumulado ?? 0;
  }

  protected creditosRestantes(id: number): number {
    return Math.max(0, this.topeActividad(id) - this.creditoActividad(id));
  }

  protected topeParaSolicitud(id: number): number {
    const regla = this.reglas.find((item) => item.id_actividad === id);
    return Math.min(regla?.tope_acumulado ?? 0, regla?.tope_por_solicitud || Infinity);
  }

  protected calcularFormula(solicitud: SolicitudCAE): string {
    if (solicitud.horas_semanales > 0) {
      return `${this.numero(solicitud.horas_semanales)} h semanales × 1 CAE = ${this.numero(solicitud.creditos_calculados)} CAE`;
    }
    const regla = this.reglas.find((item) => item.id_actividad === solicitud.id_actividad);
    if (solicitud.id_actividad === 3 && regla?.tasas_conferencia) {
      const tasa = regla.tasas_conferencia[solicitud.organizador];
      if (tasa) {
        return `${this.numero(solicitud.carga_horaria_en_minutos / 60)} h ÷ ${this.numero(tasa)} = ${this.numero(solicitud.creditos_calculados)} CAE`;
      }
    }
    if (regla?.horas_por_credito) {
      return `${this.numero(solicitud.carga_horaria_en_minutos / 60)} h ÷ ${this.numero(regla.horas_por_credito)} = ${this.numero(solicitud.creditos_calculados)} CAE`;
    }
    return `${this.numero(solicitud.creditos_calculados)} CAE calculados`;
  }

  protected fechaHora(historial: HistorialSolicitud): string {
    const match = /^(\d{4})-(\d{2})-(\d{2})[ T](\d{2}):(\d{2})/.exec(historial.fecha_hora);
    return match ? `${match[3]}-${match[2]}-${match[1]} ${match[4]}:${match[5]}` : historial.fecha_hora;
  }

  protected estadoHistorial(estado: string | null): string {
    return estado ? this.nombreEstado(estado) : 'Solicitud creada';
  }

  private cargarDatosDetalle(detalle: SolicitudCAE, alFinalizar?: () => void): void {
    this.cargandoDetalle = false;
    this.errorDetalle = '';
    this.historial = [];
    this.documentos = [];
    this.progresoSeleccionado = null;
    this.errorProgresoModal = '';
    this.errorDocumentos = '';
    this.errorHistorial = '';
    this.errorAdjunto = '';
    let pendientes = 3;
    const terminar = (): void => {
      pendientes--;
      if (pendientes === 0) {
        alFinalizar?.();
      }
    };
    this.admin.progreso(detalle.id_usuario_solicita)
      .pipe(timeout({ first: 15000 }), finalize(terminar), takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (progreso) => {
          this.progresoSeleccionado = progreso;
          this.changeDetector.markForCheck();
        },
        error: (error: unknown) => {
          this.errorProgresoModal = this.mensajeDeError(error, 'No se pudo cargar el progreso del alumno.');
          this.changeDetector.markForCheck();
        },
      });
    this.admin.documentos(detalle.id_solicitud_cae)
      .pipe(timeout({ first: 15000 }), finalize(terminar), takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (documentos) => {
          this.documentos = documentos;
          this.changeDetector.markForCheck();
        },
        error: (error: unknown) => {
          this.errorDocumentos = this.mensajeDeError(error, 'No se pudieron cargar los comprobantes.');
          this.changeDetector.markForCheck();
        },
      });
    this.admin.historial(detalle.id_solicitud_cae)
      .pipe(timeout({ first: 15000 }), finalize(terminar), takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (historial) => {
          this.historial = historial;
          this.changeDetector.markForCheck();
        },
        error: (error: unknown) => {
          this.errorHistorial = this.mensajeDeError(error, 'No se pudo cargar el historial.');
          this.changeDetector.markForCheck();
        },
      });
  }

  private enviarCambio(cambio: {
    estado: string;
    observaciones?: string;
    creditos_reconocidos?: number;
    justificacion_ajuste?: string;
  }): void {
    const actual = this.solicitud;
    if (!actual) {
      return;
    }
    this.enviando = true;
    this.errorAccion = '';
    this.admin.cambiarEstado(actual.id_solicitud_cae, cambio)
      .pipe(timeout({ first: 15000 }), finalize(() => {
        this.enviando = false;
        this.changeDetector.markForCheck();
      }), takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (actualizada) => {
          this.solicitud = actualizada;
          this.solicitudes = this.solicitudes.map((item) =>
            item.id_solicitud_cae === actualizada.id_solicitud_cae ? actualizada : item,
          );
          this.accionFormulario = '';
          this.mensajeExito = 'La solicitud se actualizó correctamente.';
          const quedanPendientes = this.solicitudes.some(
            (item) => item.id_solicitud_cae !== actualizada.id_solicitud_cae &&
              ['PENDIENTE', 'EN_REVISION'].includes(item.estado_solicitud),
          );
          this.avisoSiguiente = quedanPendientes ? '' : 'No quedan solicitudes pendientes';
          this.cargarDatosDetalle(actualizada);
          this.actualizacion.actualizarTodo();
        },
        error: (error: unknown) => {
          this.errorAccion = this.mensajeDeError(error, 'No se pudo actualizar la solicitud.');
          if (error instanceof HttpErrorResponse && error.status === 409) {
            this.admin.detalle(actual.id_solicitud_cae)
              .pipe(timeout({ first: 15000 }), takeUntilDestroyed(this.destroyRef))
              .subscribe({
              next: (actualizada) => {
                this.solicitud = actualizada;
                this.cargarDatosDetalle(actualizada);
              },
              error: (recargaError: unknown) => {
                this.errorDetalle = this.mensajeDeError(recargaError, 'No se pudo recargar la solicitud actualizada.');
              },
            });
            this.cargarSolicitudes();
          }
        },
      });
  }

  private refrescarTodo(finalizar: () => void, silenciosa: boolean): void {
    const detalleAbierto = this.modalAbierto && (this.solicitud !== null || this.alumnoDetalle !== null);
    let pendientes = detalleAbierto ? 5 : 4;
    const done = (): void => {
      pendientes--;
      if (pendientes === 0) {
        finalizar();
      }
    };
    this.cargarResumen(done, silenciosa);
    this.cargarSolicitudes(done, silenciosa);
    this.cargarSeguimiento(done, silenciosa);
    this.cargarReglas(done, silenciosa);
    if (detalleAbierto && this.solicitud) {
      let detalleCargado = false;
      this.admin.detalle(this.solicitud.id_solicitud_cae)
        .pipe(timeout({ first: 15000 }), finalize(() => {
          if (!detalleCargado) {
            done();
          }
        }), takeUntilDestroyed(this.destroyRef))
        .subscribe({
          next: (detalle) => {
            detalleCargado = true;
            this.solicitud = detalle;
            this.cargarDatosDetalle(detalle, done);
          },
          error: (error: unknown) => {
            this.errorDetalle = this.mensajeDeError(error, 'No se pudo actualizar el detalle de la solicitud.');
            this.changeDetector.markForCheck();
          },
        });
    } else if (detalleAbierto && this.alumnoDetalle) {
      this.cargarDatosAlumno(this.alumnoDetalle, done);
    }
  }

  private cargarResumen(alFinalizar?: () => void, silenciosa = false): void {
    if (!silenciosa) this.cargandoResumen = true;
    this.errorResumen = '';
    this.admin.resumen().pipe(timeout({ first: 15000 }), finalize(() => {
      this.cargandoResumen = false;
      this.changeDetector.markForCheck();
      alFinalizar?.();
    }), takeUntilDestroyed(this.destroyRef)).subscribe({
      next: (resumen) => (this.resumen = resumen),
      error: (error: unknown) => (this.errorResumen = this.mensajeDeError(error, 'No se pudo cargar el resumen administrativo.')),
    });
  }

  private cargarSolicitudes(alFinalizar?: () => void, silenciosa = false): void {
    if (!silenciosa) this.cargandoSolicitudes = true;
    this.errorSolicitudes = '';
    const filtros: Record<string, string> = { ...this.filtros };
    this.admin.solicitudesFiltradas(filtros).pipe(timeout({ first: 15000 }), finalize(() => {
      this.cargandoSolicitudes = false;
      this.changeDetector.markForCheck();
      alFinalizar?.();
    }), takeUntilDestroyed(this.destroyRef)).subscribe({
      next: (solicitudes) => (this.solicitudes = solicitudes),
      error: (error: unknown) => (this.errorSolicitudes = this.mensajeDeError(error, 'No se pudieron cargar las solicitudes.')),
    });
  }

  private cargarSeguimiento(alFinalizar?: () => void, silenciosa = false): void {
    if (!silenciosa) this.cargandoSeguimiento = true;
    this.errorSeguimiento = '';
    this.admin.seguimiento(this.busquedaSeguimiento, this.carreraSeguimiento, this.soloPendientes)
      .pipe(timeout({ first: 15000 }), finalize(() => {
        this.cargandoSeguimiento = false;
        this.changeDetector.markForCheck();
        alFinalizar?.();
      }), takeUntilDestroyed(this.destroyRef)).subscribe({
        next: (alumnos) => (this.seguimiento = alumnos),
        error: (error: unknown) => (this.errorSeguimiento = this.mensajeDeError(error, 'No se pudo cargar el seguimiento de alumnos.')),
      });
  }

  private cargarReglas(alFinalizar?: () => void, silenciosa = false): void {
    if (!silenciosa) this.cargandoReglas = true;
    this.errorReglas = '';
    this.solicitudesService.reglas().pipe(timeout({ first: 15000 }), finalize(() => {
      this.cargandoReglas = false;
      this.changeDetector.markForCheck();
      alFinalizar?.();
    }), takeUntilDestroyed(this.destroyRef)).subscribe({
      next: (reglas) => (this.reglas = reglas),
      error: (error: unknown) => (this.errorReglas = this.mensajeDeError(error, 'No se pudieron cargar los criterios de actividades.')),
    });
  }

  private mensajeDeError(error: unknown, fallback: string): string {
    if (error instanceof TimeoutError) {
      return 'El servidor tardó demasiado en responder. Intenta actualizar nuevamente.';
    }
    if (error instanceof HttpErrorResponse) {
      return (error.error as { error?: string } | null)?.error ?? fallback;
    }
    return fallback;
  }

  @HostListener('document:keydown', ['$event'])
  protected gestionarTeclado(evento: KeyboardEvent): void {
    if (!this.modalAbierto || !this.modal) return;
    if (evento.key === 'Escape') {
      evento.preventDefault();
      this.cerrarModal();
      return;
    }
    if (evento.key !== 'Tab') return;
    const controles = Array.from(this.modal.nativeElement.querySelectorAll<HTMLElement>(
      'button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
    ));
    if (!controles.length) {
      evento.preventDefault();
      this.modal.nativeElement.focus();
    } else if (evento.shiftKey && document.activeElement === controles[0]) {
      evento.preventDefault();
      controles[controles.length - 1].focus();
    } else if (!evento.shiftKey && document.activeElement === controles[controles.length - 1]) {
      evento.preventDefault();
      controles[0].focus();
    }
  }
}

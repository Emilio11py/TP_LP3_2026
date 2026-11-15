// Archivo panel-estudiante.ts
// Muestra el panel principal del estudiante con su progreso y solicitudes.
import {
  ChangeDetectorRef,
  Component,
  DestroyRef,
  ElementRef,
  OnInit,
  ViewChild,
  inject,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { TimeoutError, finalize, forkJoin, timeout } from 'rxjs';
import { ActualizacionService } from '../../nucleo/actualizacion.service';
import { AutenticacionService } from '../../nucleo/autenticacion.service';
import { truncarUnDecimal } from '../../compartido/creditos';
import { FechaPyPipe } from '../../compartido/fecha-py.pipe';
import { ProgresoCAEView } from '../../compartido/progreso-cae/progreso-cae';
import { nombreRol as traducirRol } from '../../compartido/rol';
import {
  DatosSolicitud,
  DocumentoSolicitud,
  EstudianteCAE,
  HistorialSolicitud,
  ProgresoActividad,
  ProgresoCAE,
  ReglaActividad,
  SolicitudCAE,
} from './modelos/solicitud';
import { SolicitudesService } from './solicitudes.service';

type PestanaPanel = 'progreso' | 'solicitudes';
type FiltroSolicitud = 'TODAS' | 'PENDIENTE' | 'APROBADO' | 'RECHAZADO';
type PasoModal = 'estudiantes' | 'actividades' | 'formulario';

interface VistaPreviaCAE {
  estimado: number;
  computable: number;
  formula: string;
  valida: boolean;
}

@Component({
  imports: [FechaPyPipe, ProgresoCAEView, FormsModule],
  selector: 'app-panel-estudiante',
  styleUrl: './panel-estudiante.css',
  templateUrl: './panel-estudiante.html',
})
/**
 * Panel principal del estudiante: muestra progreso, solicitudes y el flujo de alta de una nueva solicitud CAE.
 * La vista se mantiene sincronizada con la API por medio del servicio de actualizacion.
 */
export class PanelEstudiante implements OnInit {
  private readonly solicitudesService = inject(SolicitudesService);
  private readonly auth = inject(AutenticacionService);
  private readonly actualizacion = inject(ActualizacionService);
  private readonly changeDetector = inject(ChangeDetectorRef);
  private readonly destroyRef = inject(DestroyRef);

  @ViewChild('modal') private modal?: ElementRef<HTMLElement>;
  @ViewChild('botonNuevaSolicitud') private botonNuevaSolicitud?: ElementRef<HTMLButtonElement>;
  @ViewChild('entradaArchivo') private entradaArchivo?: ElementRef<HTMLInputElement>;
  private elementoEnfocadoAntesDelModal: HTMLElement | null = null;

  protected pestana: PestanaPanel =
    sessionStorage.getItem('sistema-cae-panel-tab') === 'solicitudes'
      ? 'solicitudes'
      : 'progreso';
  protected progreso: ProgresoCAE | null = null;
  protected solicitudes: SolicitudCAE[] = [];
  protected estudiantes: EstudianteCAE[] = [];
  protected estudianteSeleccionado: EstudianteCAE | null = null;
  protected busquedaEstudiante = '';
  protected progresoEstudiante: ProgresoCAE | null = null;
  protected pasoModal: PasoModal = 'actividades';
  protected confirmarDescarte = false;
  protected buscandoEstudiantes = false;
  protected errorEstudiantes = '';
  protected reglas: ReglaActividad[] = [];
  protected documentos: DocumentoSolicitud[] = [];
  protected historialDetalle: HistorialSolicitud[] = [];
  protected solicitudDetalle: SolicitudCAE | null = null;
  protected actividadSeleccionada: ReglaActividad | null = null;
  protected archivo: File | null = null;
  protected filtro: FiltroSolicitud = 'TODAS';
  protected puedeAcceder = true;
  protected modalAbierto = false;
  protected cargandoProgreso = false;
  protected cargandoSolicitudes = false;
  protected cargandoReglas = false;
  protected cargandoDetalle = false;
  protected cargandoCreacion = false;
  protected descargandoDocumento = 0;
  protected errorProgreso = '';
  protected errorSolicitudes = '';
  protected errorReglas = '';
  protected errorDetalle = '';
  protected errorFormulario = '';
  protected mensajeExito = '';
  protected mensajeDetalle = '';
  protected datosFormulario = this.formularioVacio();
  protected readonly fechaMaxima = this.fechaLocal(new Date());

  ngOnInit(): void {
    this.destroyRef.onDestroy(() => document.body.classList.remove('modal-open'));
    this.actualizacion.actualizar$
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe((silenciosa) => {
        const finalizar = this.actualizacion.registrarCarga();
        this.refrescarTodo(finalizar, silenciosa);
      });
    if (this.esRevisor) {
      this.cargarReglas();
      return;
    }
    if (!this.esEstudiante) {
      this.puedeAcceder = false;
      return;
    }
    this.cargarProgreso();
    this.cargarSolicitudes();
    this.cargarReglas();
  }

  protected actualizarTodo(): void {
    this.actualizacion.actualizarTodo();
  }

  protected get servicioActualizacion(): ActualizacionService {
    return this.actualizacion;
  }

  protected nombreRol(rol: string): string {
    return traducirRol(rol);
  }

  protected seleccionarPestana(pestana: PestanaPanel): void {
    this.pestana = pestana;
    sessionStorage.setItem('sistema-cae-panel-tab', pestana);
  }

  protected cargarProgreso(
    idUsuario?: number,
    alFinalizar?: () => void,
    silenciosa = false,
  ): void {
    if (!silenciosa) {
      this.cargandoProgreso = true;
    }
    this.errorProgreso = '';
    this.solicitudesService
      .progreso(idUsuario)
      .pipe(
        timeout({ first: 15000 }),
        finalize(() => {
          if (!silenciosa) {
            this.cargandoProgreso = false;
          }
          this.changeDetector.markForCheck();
          alFinalizar?.();
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: (progreso) => {
          if (this.esRevisor && idUsuario !== undefined) {
            this.progresoEstudiante = progreso;
          } else {
            this.progreso = progreso;
          }
          this.changeDetector.markForCheck();
        },
        error: (error: { error?: { error?: string } }) => {
          this.errorProgreso = this.mensajeDeError(error, 'No se pudo cargar tu progreso.');
          this.changeDetector.markForCheck();
        },
      });
  }

  private refrescarTodo(finalizar: () => void, silenciosa: boolean): void {
    const tareas: Array<(alFinalizar: () => void) => void> = [];
    if (this.esEstudiante) {
      tareas.push((done) => this.cargarProgreso(undefined, done, silenciosa));
      tareas.push((done) => this.cargarSolicitudes(done, silenciosa));
      tareas.push((done) => this.cargarReglas(done, silenciosa));
      const detalle = this.solicitudDetalle;
      if (detalle) {
        tareas.push((done) => this.abrirDetalle(detalle, done, silenciosa));
      }
    } else if (this.esRevisor) {
      tareas.push((done) => this.cargarReglas(done, silenciosa));
      if (this.modalAbierto && this.pasoModal === 'estudiantes') {
        tareas.push((done) =>
          this.buscarEstudiantes(this.busquedaEstudiante, done, silenciosa),
        );
      }
      const estudiante = this.estudianteSeleccionado;
      if (this.modalAbierto && estudiante) {
        tareas.push((done) =>
          this.cargarProgreso(estudiante.id_usuario, done, silenciosa),
        );
      }
    }
    if (tareas.length === 0) {
      finalizar();
      return;
    }
    let pendientes = tareas.length;
    const completarTarea = (): void => {
      pendientes--;
      if (pendientes === 0) {
        finalizar();
      }
    };
    for (const tarea of tareas) {
      tarea(completarTarea);
    }
  }

  protected cargarSolicitudes(alFinalizar?: () => void, silenciosa = false): void {
    if (!silenciosa) {
      this.cargandoSolicitudes = true;
    }
    this.errorSolicitudes = '';
    this.solicitudesService
      .listar()
      .pipe(
        timeout({ first: 15000 }),
        finalize(() => {
          if (!silenciosa) {
            this.cargandoSolicitudes = false;
          }
          this.changeDetector.markForCheck();
          alFinalizar?.();
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: (solicitudes) => {
          this.solicitudes = solicitudes.filter(
            (solicitud) => solicitud.id_actividad >= 1 && solicitud.id_actividad <= 8,
          );
          this.changeDetector.markForCheck();
        },
        error: (error: { error?: { error?: string } }) => {
          this.errorSolicitudes = this.mensajeDeError(
            error,
            'No se pudieron cargar tus solicitudes.',
          );
          this.changeDetector.markForCheck();
        },
      });
  }

  protected cargarReglas(alFinalizar?: () => void, silenciosa = false): void {
    if (!silenciosa) {
      this.cargandoReglas = true;
    }
    this.errorReglas = '';
    this.solicitudesService
      .reglas()
      .pipe(
        timeout({ first: 15000 }),
        finalize(() => {
          if (!silenciosa) {
            this.cargandoReglas = false;
          }
          this.changeDetector.markForCheck();
          alFinalizar?.();
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: (reglas) => {
          this.reglas = reglas.filter(
            (regla) => regla.id_actividad >= 1 && regla.id_actividad <= 8,
          );
          this.changeDetector.markForCheck();
        },
        error: (error: { error?: { error?: string } }) => {
          this.errorReglas = this.mensajeDeError(
            error,
            'No se pudieron cargar las reglas de las actividades.',
          );
          this.changeDetector.markForCheck();
        },
      });
  }

  protected obtenerActividad(id: number): ProgresoActividad {
    return (
      this.progreso?.por_actividad.find((actividad) => actividad.id_actividad === id) ?? {
        id_actividad: id,
        nombre: '',
        aprobado: 0,
        tope: 0,
        computable: 0,
        pendiente: 0,
        cantidad_solicitudes: 0,
      }
    );
  }

  protected get actividadesDisponibles(): ReglaActividad[] {
    return this.reglas.filter((regla) => this.disponible(regla.id_actividad));
  }

  protected get actividadesCompletas(): ReglaActividad[] {
    return this.reglas.filter((regla) => !this.disponible(regla.id_actividad));
  }

  protected get historialAprobado(): SolicitudCAE[] {
    return this.solicitudes.filter((solicitud) => solicitud.estado_solicitud === 'APROBADO');
  }

  protected get solicitudesFiltradas(): SolicitudCAE[] {
    if (this.filtro === 'TODAS') {
      return this.solicitudes;
    }
    if (this.filtro === 'PENDIENTE') {
      return this.solicitudes.filter(
        (solicitud) =>
          solicitud.estado_solicitud === 'PENDIENTE' ||
          solicitud.estado_solicitud === 'EN_REVISION',
      );
    }
    return this.solicitudes.filter((solicitud) => solicitud.estado_solicitud === this.filtro);
  }

  protected disponible(id: number): boolean {
    const avance = this.progresoParaFormulario;
    if (!avance) {
      return false;
    }
    const actividad = avance.por_actividad.find((item) => item.id_actividad === id);
    if (!actividad) {
      return false;
    }
    return actividad.tope > actividad.computable;
  }

  protected creditosDisponibles(id: number): number {
    return Math.max(0, this.topeActividad(id) - this.computableActividad(id));
  }

  protected get esRevisor(): boolean {
    return ['dir_academica', 'dir_carrera'].includes(
      this.auth.usuarioActual()?.role_acceso.trim().toLowerCase() ?? '',
    );
  }

  protected get esEstudiante(): boolean {
    return this.auth.usuarioActual()?.role_acceso.trim().toLowerCase() === 'estudiante';
  }

  protected get progresoParaFormulario(): ProgresoCAE | null {
    return this.esRevisor ? this.progresoEstudiante : this.progreso;
  }

  protected computableActividad(id: number): number {
    return this.progresoParaFormulario?.por_actividad.find((item) => item.id_actividad === id)?.computable ?? 0;
  }

  protected topeActividad(id: number): number {
    return this.reglas.find((regla) => regla.id_actividad === id)?.tope_acumulado ?? 0;
  }

  protected porcentajeActividad(id: number): number {
    const tope = this.topeActividad(id);
    return tope > 0 ? Math.round((this.computableActividad(id) / tope) * 100) : 0;
  }

  protected nombreEstudiante(estudiante: EstudianteCAE): string {
    return `${estudiante.nombres} ${estudiante.apellidos}`.trim();
  }

  protected buscarEstudiantes(
    termino: string,
    alFinalizar?: () => void,
    silenciosa = false,
  ): void {
    this.busquedaEstudiante = termino;
    if (!silenciosa) {
      this.buscandoEstudiantes = true;
    }
    this.errorEstudiantes = '';
    this.solicitudesService
      .listarEstudiantes(termino.trim())
      .pipe(
        timeout({ first: 15000 }),
        finalize(() => {
          if (!silenciosa) {
            this.buscandoEstudiantes = false;
          }
          this.changeDetector.markForCheck();
          alFinalizar?.();
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: (estudiantes) => {
          this.estudiantes = estudiantes;
          this.changeDetector.markForCheck();
        },
        error: (error: { error?: { error?: string } }) => {
          this.errorEstudiantes = this.mensajeDeError(error, 'No se pudieron cargar los estudiantes.');
          this.changeDetector.markForCheck();
        },
      });
  }

  protected seleccionarEstudiante(estudiante: EstudianteCAE): void {
    this.estudianteSeleccionado = estudiante;
    this.progresoEstudiante = null;
    this.cargandoProgreso = true;
    this.errorProgreso = '';
    this.solicitudesService
      .progreso(estudiante.id_usuario)
      .pipe(
        timeout({ first: 15000 }),
        finalize(() => {
          this.cargandoProgreso = false;
          this.changeDetector.markForCheck();
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: (progreso) => {
          this.progresoEstudiante = progreso;
          this.pasoModal = 'actividades';
          this.changeDetector.markForCheck();
        },
        error: (error: { error?: { error?: string } }) => {
          this.errorProgreso = this.mensajeDeError(error, 'No se pudo consultar el progreso del estudiante.');
          this.changeDetector.markForCheck();
        },
      });
  }

  protected cambiarEstudiante(): void {
    this.pasoModal = 'estudiantes';
    this.estudianteSeleccionado = null;
    this.progresoEstudiante = null;
    this.actividadSeleccionada = null;
    this.datosFormulario = this.formularioVacio();
    this.archivo = null;
    this.confirmarDescarte = false;
    this.buscarEstudiantes(this.busquedaEstudiante);
  }

  protected cancelarSolicitudAdministrativa(): void {
    this.confirmarDescarte = true;
  }

  protected descartarSolicitudAdministrativa(): void {
    this.confirmarDescarte = false;
    this.cerrarModal();
  }

  protected mantenerSolicitudAdministrativa(): void {
    this.confirmarDescarte = false;
  }

  protected abrirNuevaSolicitud(idActividad?: number): void {
    this.elementoEnfocadoAntesDelModal =
      document.activeElement instanceof HTMLElement ? document.activeElement : null;
    this.mensajeExito = '';
    this.errorFormulario = '';
    this.datosFormulario = this.formularioVacio();
    this.archivo = null;
    this.modalAbierto = true;
    document.body.classList.add('modal-open');
    this.actividadSeleccionada = null;
    this.confirmarDescarte = false;
    if (this.esRevisor) {
      this.pasoModal = 'estudiantes';
      this.estudianteSeleccionado = null;
      this.progresoEstudiante = null;
      this.busquedaEstudiante = '';
      this.buscarEstudiantes('');
    } else {
      this.pasoModal = 'actividades';
    }
    if (idActividad !== undefined && this.disponible(idActividad)) {
      this.elegirActividad(idActividad);
    }
    queueMicrotask(() => this.modal?.nativeElement.focus());
  }

  protected elegirActividad(id: number): void {
    const regla = this.reglas.find((item) => item.id_actividad === id);
    if (!regla || !this.disponible(id)) {
      return;
    }
    this.actividadSeleccionada = regla;
    this.pasoModal = 'formulario';
    this.errorFormulario = '';
    this.datosFormulario = this.formularioVacio(
      this.esRevisor
        ? this.estudianteSeleccionado?.carrera ?? ''
        : this.auth.usuarioActual()?.carrera ?? '',
    );
    queueMicrotask(() => this.modal?.nativeElement.focus());
  }

  protected volverAActividades(): void {
    this.actividadSeleccionada = null;
    this.pasoModal = this.esRevisor ? 'actividades' : 'actividades';
    this.errorFormulario = '';
    this.datosFormulario = this.formularioVacio(
      this.esRevisor ? this.estudianteSeleccionado?.carrera ?? '' : this.auth.usuarioActual()?.carrera ?? '',
    );
    this.archivo = null;
  }

  protected cerrarModal(): void {
    this.modalAbierto = false;
    document.body.classList.remove('modal-open');
    this.actividadSeleccionada = null;
    queueMicrotask(() => {
      if (this.elementoEnfocadoAntesDelModal?.isConnected) {
        this.elementoEnfocadoAntesDelModal.focus();
      } else {
        this.botonNuevaSolicitud?.nativeElement.focus();
      }
    });
  }

  protected gestionarTecladoModal(evento: KeyboardEvent): void {
    if (evento.key === 'Escape') {
      evento.preventDefault();
      this.cerrarModal();
      return;
    }
    if (evento.key !== 'Tab' || !this.modal) {
      return;
    }
    const elementos = Array.from(
      this.modal.nativeElement.querySelectorAll<HTMLElement>(
        'button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex="0"]',
      ),
    );
    if (elementos.length === 0) {
      evento.preventDefault();
      this.modal.nativeElement.focus();
      return;
    }
    const primero = elementos[0];
    const ultimo = elementos[elementos.length - 1];
    if (document.activeElement === this.modal.nativeElement && !evento.shiftKey) {
      evento.preventDefault();
      primero.focus();
    } else if (document.activeElement === this.modal.nativeElement && evento.shiftKey) {
      evento.preventDefault();
      ultimo.focus();
    } else if (evento.shiftKey && document.activeElement === primero) {
      evento.preventDefault();
      ultimo.focus();
    } else if (!evento.shiftKey && document.activeElement === ultimo) {
      evento.preventDefault();
      primero.focus();
    }
  }

  protected get vistaPrevia(): VistaPreviaCAE {
    const regla = this.actividadSeleccionada;
    if (!regla) {
      return { estimado: 0, computable: 0, formula: '', valida: false };
    }
    let horas: number;
    let tasa: number;
    let formula: string;
    if (regla.id_actividad === 1 || regla.id_actividad === 4) {
      horas = Number(this.datosFormulario.horasSemanales);
      tasa = 1;
      formula = `${horas || 0} h semanales × 1 CAE = ${this.formatearCAE(horas)} CAE`;
    } else {
      horas = Number(this.datosFormulario.horas);
      tasa =
        regla.id_actividad === 3
          ? (regla.tasas_conferencia?.[this.datosFormulario.organizador] ?? 0)
          : regla.horas_por_credito;
      formula =
        tasa > 0
          ? `${horas || 0} h ÷ ${tasa} = ${this.formatearCAE(truncarUnDecimal(horas / tasa))} CAE`
          : 'Selecciona el organizador para ver la tasa de reconocimiento.';
    }
    if (!(horas > 0) || !(tasa > 0) || !Number.isFinite(horas)) {
      return { estimado: 0, computable: 0, formula, valida: false };
    }
    let estimado = truncarUnDecimal(horas / tasa);
    if (regla.tope_por_solicitud && estimado > regla.tope_por_solicitud) {
      estimado = regla.tope_por_solicitud;
      formula += ` (máximo ${this.formatearCAE(regla.tope_por_solicitud)} CAE por trabajo)`;
    }
    const computable = Math.min(estimado, this.creditosDisponibles(regla.id_actividad));
    return { estimado, computable, formula, valida: true };
  }

  protected formatearCAE(valor: number): string {
    return valor.toLocaleString('es-PY', { maximumFractionDigits: 1 });
  }

  protected pendienteEntero(): number {
    return (this.progreso?.solicitudes.pendientes ?? 0) +
      (this.progreso?.solicitudes.en_revision ?? 0);
  }

  protected aceptadoEntero(): number {
    return this.progreso?.solicitudes.aprobadas ?? 0;
  }

  protected rechazadoEntero(): number {
    return this.progreso?.solicitudes.rechazadas ?? 0;
  }

  protected enRevisionEntero(): number {
    return this.progreso?.solicitudes.en_revision ?? 0;
  }

  protected get porcentajeProgreso(): number {
    return Math.min(100, this.progreso?.porcentaje ?? 0);
  }

  protected creditosReconocidos(solicitud: SolicitudCAE): number {
    if (solicitud.creditos_reconocidos != null) {
      return solicitud.creditos_reconocidos;
    }
    const tope =
      this.reglas.find((regla) => regla.id_actividad === solicitud.id_actividad)?.tope_acumulado ??
      Infinity;
    const aprobadas = this.historialAprobado
      .filter((item) => item.id_actividad === solicitud.id_actividad)
      .slice()
      .sort((a, b) => {
        const diferenciaFecha = this.fechaOrden(a).localeCompare(this.fechaOrden(b));
        return diferenciaFecha || a.id_solicitud_cae - b.id_solicitud_cae;
      });
    let computados = 0;
    for (const aprobada of aprobadas) {
      const reconocidos = Math.min(aprobada.creditos_calculados, Math.max(0, tope - computados));
      if (aprobada.id_solicitud_cae === solicitud.id_solicitud_cae) {
        return reconocidos;
      }
      computados += reconocidos;
    }
    return solicitud.creditos_calculados;
  }

  protected totalHistorial(): number {
    return this.historialAprobado.reduce(
      (total, solicitud) => total + this.creditosReconocidos(solicitud),
      0,
    );
  }

  protected horasSolicitud(solicitud: SolicitudCAE): number {
    if (solicitud.id_actividad === 1 || solicitud.id_actividad === 4) {
      return solicitud.horas_semanales * solicitud.semanas;
    }
    return solicitud.carga_horaria_en_minutos / 60;
  }

  protected nombreEstado(estado: string): string {
    switch (estado) {
      case 'PENDIENTE':
        return 'Pendiente';
      case 'EN_REVISION':
        return 'En revisión';
      case 'APROBADO':
        return 'Aprobada';
      case 'RECHAZADO':
        return 'Rechazada';
      default:
        return estado;
    }
  }

  protected estadoVisible(estado: string): string {
    return estado.toLowerCase().replace('_', '-');
  }

  protected seleccionarArchivo(evento: Event): void {
    const input = evento.target as HTMLInputElement;
    const archivo = input.files?.[0] ?? null;
    this.errorFormulario = '';
    if (!archivo) {
      this.archivo = null;
      return;
    }
    const extensionValida = /\.(pdf|jpe?g|png)$/i.test(archivo.name);
    const tipoValido =
      !archivo.type ||
      ['application/pdf', 'image/jpeg', 'image/png'].includes(archivo.type.toLowerCase());
    if (!extensionValida || !tipoValido || archivo.size > 5 * 1024 * 1024) {
      this.errorFormulario = 'El comprobante debe ser PDF, JPG o PNG y pesar como máximo 5 MB.';
      input.value = '';
      this.archivo = null;
      return;
    }
    this.archivo = archivo;
  }

  protected quitarArchivo(): void {
    this.archivo = null;
    if (this.entradaArchivo) {
      this.entradaArchivo.nativeElement.value = '';
    }
  }

  protected solicitarDescarte(): void {
    this.confirmarDescarte = true;
  }

  protected crearSolicitud(): void {
    const regla = this.actividadSeleccionada;
    if (!regla || !this.validarFormulario(regla)) {
      return;
    }
    const datos: DatosSolicitud = {
      id_actividad: regla.id_actividad,
      carrera: this.datosFormulario.carrera,
    };
    if (this.esRevisor && this.estudianteSeleccionado) {
      datos.id_usuario_solicitante = this.estudianteSeleccionado.id_usuario;
    }
    if (regla.id_actividad === 1 || regla.id_actividad === 4) {
      datos.materia = this.datosFormulario.materia.trim();
      datos.nombre_actividad = datos.materia;
      datos.semanas = Number(this.datosFormulario.semanas);
      datos.horas_semanales = Number(this.datosFormulario.horasSemanales);
    } else {
      datos.nombre_actividad = this.datosFormulario.nombre.trim();
      datos.fecha_actividad = this.datosFormulario.fecha;
      datos.horas = Number(this.datosFormulario.horas);
      if (regla.id_actividad === 3) {
        datos.organizador = this.datosFormulario.organizador;
      }
    }
    this.cargandoCreacion = true;
    this.errorFormulario = '';
    this.solicitudesService
      .crear(datos)
      .pipe(timeout({ first: 15000 }), takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (respuesta) => this.subirComprobanteSiCorresponde(respuesta.id_solicitud_cae),
        error: (error: { error?: { error?: string } }) => {
          this.cargandoCreacion = false;
          this.errorFormulario = this.mensajeDeError(error, 'No se pudo crear la solicitud.');
          this.changeDetector.markForCheck();
        },
      });
  }

  protected abrirDetalle(
    solicitud: SolicitudCAE,
    alFinalizar?: () => void,
    silenciosa = false,
  ): void {
    this.solicitudDetalle = solicitud;
    if (!silenciosa) {
      this.documentos = [];
      this.errorDetalle = '';
      this.mensajeDetalle = '';
    }
    if (!silenciosa) {
      this.cargandoDetalle = true;
    }
    forkJoin({
      solicitud: this.solicitudesService
        .detalle(solicitud.id_solicitud_cae)
        .pipe(timeout({ first: 15000 })),
      documentos: this.solicitudesService
        .documentos(solicitud.id_solicitud_cae)
        .pipe(timeout({ first: 15000 })),
      historial: this.solicitudesService
        .historial(solicitud.id_solicitud_cae)
        .pipe(timeout({ first: 15000 })),
    })
      .pipe(
        finalize(() => {
          if (!silenciosa) {
            this.cargandoDetalle = false;
          }
          this.changeDetector.markForCheck();
          alFinalizar?.();
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: (respuesta) => {
          this.solicitudDetalle = respuesta.solicitud;
          this.documentos = respuesta.documentos;
          this.historialDetalle = respuesta.historial;
          this.changeDetector.markForCheck();
        },
        error: (error: { error?: { error?: string } }) => {
          this.errorDetalle = this.mensajeDeError(
            error,
            'No se pudo cargar el detalle de la solicitud.',
          );
          this.changeDetector.markForCheck();
        },
      });
  }

  protected cerrarDetalle(): void {
    this.solicitudDetalle = null;
    this.documentos = [];
    this.historialDetalle = [];
    this.errorDetalle = '';
  }

  protected descargarDocumento(documento: DocumentoSolicitud): void {
    this.descargandoDocumento = documento.id_documento;
    this.errorDetalle = '';
    this.solicitudesService
      .descargarDocumento(documento.id_documento)
      .pipe(
        timeout({ first: 15000 }),
        finalize(() => {
          this.descargandoDocumento = 0;
          this.changeDetector.markForCheck();
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: (contenido) => {
          const url = URL.createObjectURL(contenido);
          const enlace = document.createElement('a');
          enlace.href = url;
          enlace.download = `comprobante-${documento.id_documento}`;
          enlace.click();
          window.setTimeout(() => URL.revokeObjectURL(url), 60000);
        },
        error: (error: { error?: { error?: string } }) => {
          this.errorDetalle = this.mensajeDeError(error, 'No se pudo descargar el documento.');
          this.changeDetector.markForCheck();
        },
      });
  }

  protected verDocumento(documento: DocumentoSolicitud): void {
    if (this.descargandoDocumento !== 0) {
      return;
    }
    this.descargandoDocumento = documento.id_documento;
    this.errorDetalle = '';
    const pestaña = window.open('', '_blank');
    if (pestaña) {
      pestaña.opener = null;
    }
    this.solicitudesService
      .descargarDocumento(documento.id_documento, true)
      .pipe(
        timeout({ first: 15000 }),
        finalize(() => {
          this.descargandoDocumento = 0;
          this.changeDetector.markForCheck();
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: (contenido) => {
          if (!pestaña) {
            this.errorDetalle = 'El navegador bloqueó la pestaña del comprobante.';
            return;
          }
          const url = URL.createObjectURL(contenido);
          pestaña.location.href = url;
          window.setTimeout(() => URL.revokeObjectURL(url), 60000);
        },
        error: (error: { error?: { error?: string } }) => {
          pestaña?.close();
          this.errorDetalle = this.mensajeDeError(error, 'No se pudo abrir el documento.');
          this.changeDetector.markForCheck();
        },
      });
  }

  private subirComprobanteSiCorresponde(idSolicitud: number): void {
    if (!this.archivo) {
      this.finalizarCreacion('La solicitud se creó correctamente.');
      return;
    }
    this.solicitudesService
      .subirDocumento(
        idSolicitud,
        this.archivo,
        this.datosFormulario.tipoDocumento,
        this.datosFormulario.observaciones.trim(),
      )
      .pipe(
        timeout({ first: 15000 }),
        finalize(() => {
          this.cargandoCreacion = false;
          this.changeDetector.markForCheck();
        }),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe({
        next: () =>
          this.finalizarCreacion('La solicitud y su comprobante se guardaron correctamente.'),
        error: (error: { error?: { error?: string } }) => {
          const mensaje = this.mensajeDeError(error, 'no se pudo adjuntar el comprobante');
          this.finalizarCreacion(`La solicitud se creó, pero ${mensaje}.`);
        },
      });
  }

  private finalizarCreacion(mensaje: string): void {
    this.cargandoCreacion = false;
    this.mensajeExito = mensaje;
    this.cerrarModal();
    if (this.esRevisor && this.estudianteSeleccionado) {
      this.cargarProgreso(this.estudianteSeleccionado.id_usuario);
    } else {
      this.cargarProgreso();
      this.cargarSolicitudes();
    }
    this.changeDetector.markForCheck();
  }

  private validarFormulario(regla: ReglaActividad): boolean {
    const esMateria = regla.id_actividad === 1 || regla.id_actividad === 4;
    if (esMateria) {
      if (
        !this.datosFormulario.materia.trim() ||
        !Number.isInteger(Number(this.datosFormulario.semanas)) ||
        !(Number(this.datosFormulario.semanas) > 0) ||
        !(Number(this.datosFormulario.horasSemanales) > 0)
      ) {
        this.errorFormulario =
          'Completa la materia, las semanas y las horas semanales con valores mayores a cero.';
        return false;
      }
    } else if (
      !this.datosFormulario.nombre.trim() ||
      !(Number(this.datosFormulario.horas) > 0) ||
      !this.datosFormulario.fecha
    ) {
      this.errorFormulario = 'Completa el nombre, la fecha y las horas con valores mayores a cero.';
      return false;
    } else if (this.datosFormulario.fecha > this.fechaMaxima) {
      this.errorFormulario = 'La fecha de actividad no puede ser futura.';
      return false;
    }
    if (regla.id_actividad === 3 && !this.datosFormulario.organizador) {
      this.errorFormulario = 'Selecciona quién organizó la conferencia.';
      return false;
    }
    if (!this.datosFormulario.carrera) {
      this.errorFormulario = 'Selecciona la carrera del estudiante.';
      return false;
    }
    if (this.archivo && this.archivo.size > 5 * 1024 * 1024) {
      this.errorFormulario = 'El comprobante no puede superar los 5 MB.';
      return false;
    }
    return true;
  }

  private formularioVacio(carrera = ''): {
    nombre: string;
    fecha: string;
    horas: number | null;
    materia: string;
    semanas: number | null;
    horasSemanales: number | null;
    organizador: string;
    tipoDocumento: string;
    observaciones: string;
    carrera: string;
  } {
    return {
      nombre: '',
      fecha: this.fechaLocal(new Date()),
      horas: null,
      materia: '',
      semanas: null,
      horasSemanales: null,
      organizador: '',
      tipoDocumento: 'CERTIFICADO',
      observaciones: '',
      carrera: this.normalizarCarrera(carrera),
    };
  }

  private normalizarCarrera(carrera: string): string {
    switch (carrera.toLowerCase().trim()) {
      case 'inf. informatica':
      case 'informática':
      case 'informatica':
      case 'ing. informatica':
      case 'ing. informática':
        return 'Ing. Informática';
      case 'ing. quimica':
      case 'ing. química':
        return 'Ing. Química';
      case 'ing. industrial':
        return 'Ing. Industrial';
      default:
        return '';
    }
  }

  private fechaLocal(fecha: Date): string {
    const año = fecha.getFullYear();
    const mes = String(fecha.getMonth() + 1).padStart(2, '0');
    const dia = String(fecha.getDate()).padStart(2, '0');
    return `${año}-${mes}-${dia}`;
  }

  private fechaOrden(solicitud: SolicitudCAE): string {
    return solicitud.fecha_aprobacion_o_rechazo || solicitud.fecha_solicitud;
  }

  private mensajeDeError(error: { error?: { error?: string } }, alternativo: string): string {
    if (error instanceof TimeoutError) {
      return 'El servidor tardó demasiado en responder. Comprueba que el backend esté activo.';
    }
    return error.error?.error ?? alternativo;
  }
}

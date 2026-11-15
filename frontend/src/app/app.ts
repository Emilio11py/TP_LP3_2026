// Archivo app.ts
// Componente raiz de Angular que decide la seccion disponible por rol y mantiene la sesion.
import {
  ChangeDetectorRef,
  Component,
  DestroyRef,
  HostListener,
  OnInit,
  effect,
  inject,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Subscription, TimeoutError, finalize, interval, timeout } from 'rxjs';
import { ActualizacionService } from './nucleo/actualizacion.service';
import { AutenticacionService } from './nucleo/autenticacion.service';
import { Usuario } from './modelos/usuario';
import { nombreRol } from './compartido/rol';
import { GestionUsuarios } from './modulos/gestion-usuarios/gestion-usuarios';
import { PanelEstudiante } from './modulos/panel-estudiante/panel-estudiante';
import { CriterioCAE } from './modulos/criterio-cae/criterio-cae';
import { PanelAdministrativo } from './modulos/panel-administrativo/panel-administrativo';

type Seccion = 'usuario' | 'estudiante' | 'administrativo' | 'gestion-usuarios';
type PestanaAcceso = 'ingresar' | 'registrarme';

@Component({
  imports: [FormsModule, GestionUsuarios, PanelEstudiante, PanelAdministrativo, CriterioCAE],
  selector: 'app-root',
  templateUrl: './app.html',
})
/**
 * Componente raiz que decide la seccion activa por rol e inicia la sesion del usuario.
 * El estado se conserva en sessionStorage para que la experiencia sea consistente al recargar.
 */
export class Aplicacion implements OnInit {
  private readonly authService = inject(AutenticacionService);
  private readonly changeDetector = inject(ChangeDetectorRef);
  private readonly destroyRef = inject(DestroyRef);
  private readonly actualizacion = inject(ActualizacionService);
  private actualizacionAutomatica?: Subscription;

  protected readonly auth = this.authService;
  protected pestana: PestanaAcceso = 'ingresar';
  protected seccion: Seccion = 'usuario';
  protected nroCedula = '';
  protected contrasenha = '';
  protected mostrarContrasenha = false;
  protected mostrarContrasenhaRegistro = false;
  protected registro = {
    nro_cedula: '',
    nombres: '',
    apellidos: '',
    codigo_matricula: '',
    email: '',
    telefono_celular: '',
    contrasenha: '',
    role_acceso: 'estudiante',
    carrera: '',
  };
  protected cargando = false;
  protected mensajeError = '';
  protected mensajeRegistro = '';
  protected registroEnviado = false;

  constructor() {
    effect(() => {
      if (this.authService.usuarioActual()) {
        this.iniciarActualizacionAutomatica();
      } else {
        this.detenerActualizacionAutomatica();
      }
    });
  }

  ngOnInit(): void {
    this.cargando = true;
    this.authService
      .restaurarSesion()
      .pipe(
        timeout({ first: 15000 }),
        finalize(() => {
          this.cargando = false;
          this.changeDetector.markForCheck();
        }),
      )
      .subscribe({
        next: (usuario) => {
          if (usuario) {
            this.seccion = this.seccionInicial(usuario);
            this.iniciarActualizacionAutomatica();
          } else if (this.authService.sesionExpirada()) {
            this.mensajeError = 'Tu sesión expiró, volvé a iniciar sesión';
          }
          this.changeDetector.markForCheck();
        },
        error: () => {
          this.mensajeError =
            'No se pudo verificar la sesión. Comprueba que el backend esté activo e intenta nuevamente.';
          this.changeDetector.markForCheck();
        },
      });
  }

  protected seleccionarPestana(pestana: PestanaAcceso): void {
    this.pestana = pestana;
    this.mostrarContrasenhaRegistro = false;
    this.mensajeError = '';
    this.mensajeRegistro = '';
    this.registroEnviado = false;
  }

  protected seleccionarSeccion(seccion: Seccion): void {
    this.seccion = seccion;
    sessionStorage.setItem('sistema-cae-seccion', seccion);
  }

  protected registrarse(): void {
    this.mensajeError = '';
    this.mensajeRegistro = '';
    this.cargando = true;
    this.authService
      .registrarse(this.registro)
      .pipe(
        timeout({ first: 15000 }),
        finalize(() => {
          this.cargando = false;
          this.changeDetector.markForCheck();
        }),
      )
      .subscribe({
        next: (respuesta) => {
          this.mensajeRegistro = respuesta.mensaje;
          this.registroEnviado = true;
          this.registro = {
            nro_cedula: '',
            nombres: '',
            apellidos: '',
            codigo_matricula: '',
            email: '',
            telefono_celular: '',
            contrasenha: '',
            role_acceso: 'estudiante',
            carrera: '',
          };
          this.changeDetector.markForCheck();
        },
        error: (error: { error?: { error?: string } }) => {
          this.mensajeError = this.mensajeDeError(
            error,
            'No se pudo enviar la solicitud. Intente nuevamente.',
          );
          this.changeDetector.markForCheck();
        },
      });
  }

  protected ingresar(): void {
    this.mensajeError = '';
    this.cargando = true;
    this.authService.iniciarSesion(this.nroCedula.trim(), this.contrasenha).subscribe({
      next: (usuario) => {
        this.seccion = this.seccionInicial(usuario);
        this.iniciarActualizacionAutomatica();
        this.cargando = false;
      },
      error: (error: { error?: { error?: string } }) => {
        this.mensajeError = error.error?.error ?? 'No se pudo iniciar sesión. Intente nuevamente.';
        this.cargando = false;
      },
    });
  }

  protected cerrarSesion(): void {
    this.mensajeError = '';
    this.cargando = true;
    this.authService.cerrarSesion().subscribe({
      next: () => {
        this.detenerActualizacionAutomatica();
        this.seleccionarSeccion('usuario');
        this.nroCedula = '';
        this.contrasenha = '';
        this.cargando = false;
      },
      error: () => {
        this.mensajeError = 'No se pudo cerrar la sesión. Intente nuevamente.';
        this.cargando = false;
      },
    });
  }

  protected nombreCompleto(usuario: Usuario): string {
    return `${usuario.nombres} ${usuario.apellidos}`.trim();
  }

  private mensajeDeError(error: { error?: { error?: string } }, fallback: string): string {
    if (error instanceof TimeoutError) {
      return 'El servidor tardó demasiado en responder. Comprueba que el backend esté activo en localhost:8080.';
    }
    if (!error.error?.error || error.error.error === 'Ruta no encontrada') {
      return fallback;
    }
    return error.error.error;
  }

  protected nombreRol(rol: string): string {
    return nombreRol(rol);
  }

  protected nombreCarrera(carrera: string): string {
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
        return carrera;
    }
  }

  protected get esAdministrativo(): boolean {
    const role = this.auth.usuarioActual()?.role_acceso.toLowerCase().trim();
    return role === 'dir_academica' || role === 'dir_carrera';
  }

  protected actualizarAlVolver(): void {
    if (document.visibilityState === 'visible' && this.authService.usuarioActual()) {
      this.actualizacion.actualizarTodo(true);
    }
  }

  @HostListener('document:visibilitychange')
  protected alCambiarVisibilidad(): void {
    this.actualizarAlVolver();
  }

  private seccionInicial(usuario: Usuario): Seccion {
    const guardada = sessionStorage.getItem('sistema-cae-seccion');
    const rol = usuario.role_acceso.toLowerCase().trim();
    const esAdministrativo = rol === 'dir_academica' || rol === 'dir_carrera';
    const permitidas: Seccion[] = esAdministrativo
      ? ['usuario', 'estudiante', 'administrativo', 'gestion-usuarios']
      : ['usuario', 'estudiante'];
    const seccion = permitidas.find((permitida) => permitida === guardada) ?? 'usuario';
    sessionStorage.setItem('sistema-cae-seccion', seccion);
    return seccion;
  }

  private iniciarActualizacionAutomatica(): void {
    if (this.actualizacionAutomatica) {
      return;
    }
    this.actualizacionAutomatica = interval(30000)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => {
        if (document.visibilityState === 'visible' && this.authService.usuarioActual()) {
          this.actualizacion.actualizarTodo(true);
        }
      });
  }

  private detenerActualizacionAutomatica(): void {
    this.actualizacionAutomatica?.unsubscribe();
    this.actualizacionAutomatica = undefined;
  }
}

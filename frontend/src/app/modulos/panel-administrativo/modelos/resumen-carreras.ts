// Archivo resumen-carreras.ts
// AÑADIDO PARA EXAMEN FINAL 1
// Interfaces de la respuesta de resumen por carrera.
export interface ResumenCarrera {
  carrera: string;
  total_alumnos: number;
  promedio_cae: number;
  completaron: number;
  porcentaje_cumplimiento: number;
}

export interface ResumenCarreras {
  carreras: ResumenCarrera[];
  totales: ResumenCarrera;
}

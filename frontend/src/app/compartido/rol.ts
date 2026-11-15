// Archivo rol.ts
// Traduce los roles del backend a nombres visibles para el usuario.
export function nombreRol(rol: string): string {
  switch (rol.toLowerCase().trim()) {
    case 'estudiante':
      return 'Alumno';
    case 'dir_academica':
      return 'Dirección Académica';
    case 'dir_carrera':
      return 'Dirección de Carrera';
    default:
      return rol;
  }
}

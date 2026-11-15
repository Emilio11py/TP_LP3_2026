// Archivo fecha-py.pipe.ts
// Formatea fechas con el patron DD-MM-AAAA usado en la app.
import { Pipe, PipeTransform } from '@angular/core';

@Pipe({
  name: 'fechaPy',
  standalone: true,
})
export class FechaPyPipe implements PipeTransform {
  transform(valor: string | null | undefined): string {
    if (!valor) {
      return '—';
    }
    const coincidencia = /^(\d{4})-(\d{2})-(\d{2})(?:T.*)?$/.exec(valor.trim());
    if (!coincidencia) {
      return '—';
    }
    const [, anio, mes, dia] = coincidencia;
    const fecha = new Date(Date.UTC(Number(anio), Number(mes) - 1, Number(dia)));
    if (
      fecha.getUTCFullYear() !== Number(anio) ||
      fecha.getUTCMonth() !== Number(mes) - 1 ||
      fecha.getUTCDate() !== Number(dia)
    ) {
      return '—';
    }
    return `${dia}-${mes}-${anio}`;
  }
}

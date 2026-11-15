export function truncarUnDecimal(valor: number): number {
  return Math.trunc(valor * 10 + 1e-9) / 10;
}

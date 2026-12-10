import type { FleetVehicle, VehicleBody, VehiclePatch } from '@/hooks/use-fleet'

export const emptyVehicle = { registrationNumber: '', vehicleTypeCode: '', length: '', breadth: '', capacity: '', trailers: '' }

/** Only the filled-in optional fields are sent. */
export function vehicleInput(v: typeof emptyVehicle): VehicleBody {
  const trailerNumbers = v.trailers.split(',').map((t) => t.trim()).filter(Boolean)
  return {
    registrationNumber: v.registrationNumber,
    vehicleTypeCode: v.vehicleTypeCode,
    ...(v.length ? { length: Number(v.length) } : {}),
    ...(v.breadth ? { breadth: Number(v.breadth) } : {}),
    ...(v.capacity ? { capacity: Number(v.capacity) } : {}),
    ...(trailerNumbers.length ? { trailerNumbers } : {}),
  }
}

/** The edit form for an existing vehicle. */
export function vehicleForm(v: FleetVehicle): typeof emptyVehicle {
  const n = (x: number | null) => (x == null ? '' : String(x))
  return { registrationNumber: v.registrationNumber ?? '', vehicleTypeCode: v.vehicleTypeCode ?? '', length: n(v.length), breadth: n(v.breadth), capacity: n(v.capacity), trailers: (v.trailerNumbers ?? []).join(', ') }
}

/** Every field is sent; an empty size or capacity clears it. */
export function vehiclePatch(v: typeof emptyVehicle): VehiclePatch {
  const num = (x: string) => (x.trim() ? Number(x) : null)
  return {
    registrationNumber: v.registrationNumber,
    vehicleTypeCode: v.vehicleTypeCode,
    length: num(v.length),
    breadth: num(v.breadth),
    capacity: num(v.capacity),
    trailerNumbers: v.trailers.split(',').map((t) => t.trim()).filter(Boolean),
  }
}

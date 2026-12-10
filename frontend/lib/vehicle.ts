import type { VehicleBody } from '@/hooks/use-fleet'

export const emptyVehicle = { registrationNumber: '', vehicleType: '', length: '', breadth: '', capacity: '', trailers: '' }

/** Only the filled-in optional fields are sent. */
export function vehicleInput(v: typeof emptyVehicle): VehicleBody {
  const trailerNumbers = v.trailers.split(',').map((t) => t.trim()).filter(Boolean)
  return {
    registrationNumber: v.registrationNumber,
    vehicleType: v.vehicleType,
    ...(v.length ? { length: Number(v.length) } : {}),
    ...(v.breadth ? { breadth: Number(v.breadth) } : {}),
    ...(v.capacity ? { capacity: Number(v.capacity) } : {}),
    ...(trailerNumbers.length ? { trailerNumbers } : {}),
  }
}

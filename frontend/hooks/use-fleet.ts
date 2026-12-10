'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { get, patch, post, put } from '@/lib/api'

import type { FieldExecutive } from '@/lib/bookings'

export interface Carrier {
  code: string
  name: string | null
  contactName: string | null
  contactPhone: string | null
  contactEmail: string | null
  backupEmail: string | null
  vehicleTypeCodes: string[]
  branchCodes: string[]
  isActive: boolean | null
}
export interface VendorAccount { code: string; username: string; fullName: string | null }
export interface FleetVehicle {
  code: string
  registrationNumber: string | null
  vehicleTypeCode: string | null
  length: number | null
  breadth: number | null
  capacity: number | null
  trailerNumbers: string[] | null
  isActive: boolean | null
}
export interface CarrierDetail extends Carrier { vehicles: FleetVehicle[]; fieldExecutives: FieldExecutive[]; users: VendorAccount[] }

export const useVehicles = () => useQuery({ queryKey: ['fleet', 'vehicles'], queryFn: () => get<(FleetVehicle & { carrierCode: string | null })[]>('/vehicles') })
export const useCarriers = (enabled = true) => useQuery({ queryKey: ['fleet', 'carriers'], queryFn: () => get<Carrier[]>('/carriers'), enabled })
export const useCarrier = (code: string) => useQuery({ queryKey: ['fleet', 'carrier', code], queryFn: () => get<CarrierDetail>(`/carriers/${code}`) })

export interface CarrierPatch { name?: string; contactName?: string | null; contactPhone?: string | null; contactEmail?: string | null; backupEmail?: string | null; vehicleTypeCodes?: string[]; branchCodes?: string[]; isActive?: boolean }
export interface VehiclePatch { registrationNumber?: string; vehicleTypeCode?: string; length?: number | null; breadth?: number | null; capacity?: number | null; trailerNumbers?: string[]; isActive?: boolean }
export interface VehicleBody { registrationNumber: string; vehicleTypeCode: string; length?: number; breadth?: number; capacity?: number; trailerNumbers?: string[] }

function useFleetWrite<V, R>(fn: (v: V) => Promise<R>) {
  const qc = useQueryClient()
  return useMutation({ mutationFn: fn, onSettled: () => Promise.all(['fleet', 'vehicle-types', 'users'].map((k) => qc.invalidateQueries({ queryKey: [k] }))) })
}

export const useCreateCarrier = () => useFleetWrite((v: { name: string; contactName?: string; contactPhone?: string; contactEmail?: string; backupEmail?: string; vehicleTypeCodes?: string[]; branchCodes?: string[] }) => post<Carrier>('/carriers', v))
export const useCreateVehicleType = () => useFleetWrite((v: { name: string; description?: string }) => post('/vehicle-types', v))
export const useUpdateVehicleType = () => useFleetWrite(({ code, ...v }: { code: string; name?: string; description?: string | null; isActive?: boolean }) => patch(`/vehicle-types/${code}`, v))
export const useAddVehicle = (carrier: string) => useFleetWrite((v: VehicleBody) => post(`/carriers/${carrier}/vehicles`, v))
export const useLinkVendor = (carrier: string) => useFleetWrite((userCode: string) => put<void>(`/carriers/${carrier}/users/${userCode}`, {}))
export const useCreateVehicle = () => useFleetWrite(({ carrierCode, ...v }: VehicleBody & { carrierCode: string }) => post(`/carriers/${carrierCode}/vehicles`, v))
export const useUpdateCarrier = (code: string) => useFleetWrite((v: CarrierPatch) => patch<Carrier>(`/carriers/${code}`, v))
export const useUpdateVehicle = () => useFleetWrite(({ code, ...v }: VehiclePatch & { code: string }) => patch<FleetVehicle>(`/vehicles/${code}`, v))

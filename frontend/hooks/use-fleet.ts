'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { del, get, post, put } from '@/lib/api'

export interface Carrier { code: string; name: string | null; contactName: string | null; contactPhone: string | null; contactEmail: string | null; isActive: boolean | null }
export interface CarrierUser { code: string; userCode: string; username: string | null; fullName: string | null }
export interface FleetVehicle { code: string; registrationNumber: string | null; vehicleType: string | null; isActive: boolean | null }
export interface FleetDriver { code: string; name: string | null; phone: string | null; licenseNumber: string | null; isActive: boolean | null }
export interface CarrierDetail extends Carrier { vehicles: FleetVehicle[]; drivers: FleetDriver[]; users: CarrierUser[] }

export const useCarriers = () => useQuery({ queryKey: ['fleet', 'carriers'], queryFn: () => get<Carrier[]>('/carriers') })
export const useCarrier = (code: string) => useQuery({ queryKey: ['fleet', 'carrier', code], queryFn: () => get<CarrierDetail>(`/carriers/${code}`) })

function useFleetWrite<V, R>(fn: (v: V) => Promise<R>) {
  const qc = useQueryClient()
  return useMutation({ mutationFn: fn, onSettled: () => qc.invalidateQueries({ queryKey: ['fleet'] }).then(() => qc.invalidateQueries({ queryKey: ['vehicle-types'] })) })
}

export const useCreateCarrier = () => useFleetWrite((v: { name: string; contactName?: string; contactPhone?: string; contactEmail?: string }) => post<Carrier>('/carriers', v))
export const useCreateVehicleType = () => useFleetWrite((v: { name: string }) => post('/vehicle-types', v))
export const useAddVehicle = (carrier: string) => useFleetWrite((v: { registrationNumber: string; vehicleType: string }) => post(`/carriers/${carrier}/vehicles`, v))
export const useAddDriver = (carrier: string) => useFleetWrite((v: { name: string; phone?: string }) => post(`/carriers/${carrier}/drivers`, v))
export const useLinkVendor = (carrier: string) => useFleetWrite((userCode: string) => put<void>(`/carriers/${carrier}/users/${userCode}`, {}))
export const useUnlinkVendor = (carrier: string) => useFleetWrite((userCode: string) => del<void>(`/carriers/${carrier}/users/${userCode}`))

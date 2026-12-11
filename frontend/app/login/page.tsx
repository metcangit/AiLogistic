'use client'

import { useEffect } from 'react'
import { useRouter, useSearchParams } from 'next/navigation'
import { Suspense } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { Loader2 } from 'lucide-react'
import { useAuth } from '@/lib/auth'
import { homeFor } from '@/lib/permissions'
import { ApiError } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Field } from '@/components/ui/field'
import { Alert } from '@/components/ui/alert'
import { Logo } from '@/components/logo'
import { ThemeToggle } from '@/components/theme-toggle'

const schema = z.object({
  email: z.string().trim().min(1, 'Enter your email').email('Enter a valid email address'),
  password: z.string().min(1, 'Enter your password'),
})
type Values = z.infer<typeof schema>

function safeNext(next: string | null) {
  return next && next.startsWith('/') && !next.startsWith('//') ? next : null
}

function LoginForm() {
  const { status, user, login } = useAuth()
  const router = useRouter()
  const next = safeNext(useSearchParams().get('next'))

  const form = useForm<Values>({ resolver: zodResolver(schema), defaultValues: { email: '', password: '' } })
  const { errors, isSubmitting } = form.formState

  useEffect(() => {
    if (status === 'signed-in') router.replace(next ?? homeFor(user?.role))
  }, [status, next, user, router])

  async function onSubmit(values: Values) {
    try {
      const signedIn = await login(values.email, values.password)
      router.replace(next ?? homeFor(signedIn.role))
    } catch (e) {
      const message =
        e instanceof ApiError && e.status === 401
          ? 'That email and password don’t match an active account.'
          : e instanceof ApiError
            ? e.message
            : 'Can’t reach the server. Check that the API is running.'
      form.setError('root', { message })
    }
  }

  return (
    <form onSubmit={form.handleSubmit(onSubmit)} noValidate className="grid gap-4">
      {errors.root && <Alert>{errors.root.message}</Alert>}
      <Field id="email" label="Email" error={errors.email?.message}>
        <Input type="email" autoComplete="username" autoFocus {...form.register('email')} />
      </Field>
      <Field id="password" label="Password" error={errors.password?.message}>
        <Input type="password" autoComplete="current-password" {...form.register('password')} />
      </Field>
      <Button type="submit" size="lg" disabled={isSubmitting} className="mt-1">
        {isSubmitting && <Loader2 className="animate-spin" />}
        Sign in
      </Button>
    </form>
  )
}

export default function LoginPage() {
  return (
    <main className="grid min-h-dvh lg:grid-cols-[5fr_6fr]">
      <section className="relative hidden overflow-hidden bg-sidebar p-10 text-sidebar-foreground lg:flex lg:flex-col lg:justify-between">
        <Logo light className="text-white" />
        <RouteArt />
        <p className="max-w-sm text-sm leading-relaxed text-sidebar-foreground/80">
          Cities, branches and the people who run them, in one place for your operations team.
        </p>
      </section>
      <section className="relative flex items-center justify-center px-6 py-16">
        <div className="absolute right-4 top-4"><ThemeToggle /></div>
        <div className="grid w-full max-w-sm gap-6">
          <Logo className="lg:hidden" />
          <div className="grid gap-1">
            <h1 className="text-2xl font-semibold tracking-tight">Sign in</h1>
            <p className="text-sm text-muted-foreground">Use the account your administrator created for you.</p>
          </div>
          <Suspense>
            <LoginForm />
          </Suspense>
        </div>
      </section>
    </main>
  )
}

/** A quiet network of route lines between depots: the one decorative moment in the app. */
function RouteArt() {
  const nodes = [
    [60, 250], [150, 120], [230, 300], [320, 170], [400, 260], [300, 60], [120, 360], [420, 90],
  ] as const
  const links = [[0, 1], [1, 3], [0, 2], [2, 4], [3, 4], [1, 5], [5, 7], [3, 7], [0, 6], [6, 2]] as const
  return (
    <svg viewBox="0 0 480 420" className="mx-auto w-full max-w-md" aria-hidden>
      {links.map(([a, b], i) => (
        <line key={i} x1={nodes[a][0]} y1={nodes[a][1]} x2={nodes[b][0]} y2={nodes[b][1]} stroke="#2d5561" strokeWidth="1.5" strokeDasharray="4 6" />
      ))}
      {nodes.map(([x, y], i) => (
        <g key={i}>
          <circle cx={x} cy={y} r={i === 3 ? 9 : 5} fill={i === 3 ? '#7fd3c9' : '#1e4c57'} />
          {i === 3 && <circle cx={x} cy={y} r="18" fill="none" stroke="#7fd3c9" strokeOpacity=".35" />}
        </g>
      ))}
    </svg>
  )
}

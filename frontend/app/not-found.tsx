import Link from 'next/link'
import { Button } from '@/components/ui/button'

export default function NotFound() {
  return (
    <main className="grid min-h-dvh place-items-center p-6 text-center">
      <div className="grid gap-3">
        <h1 className="text-xl font-semibold">This page doesn’t exist</h1>
        <p className="text-sm text-muted-foreground">Check the address, or go back to the console.</p>
        <Button asChild className="justify-self-center">
          <Link href="/">Go to your start page</Link>
        </Button>
      </div>
    </main>
  )
}

const agentUrl = 'https://qlpu2heoudk22iokogmtpmoh.apps.metcan.io/websites/1/twitter?embed=1' // the hosted agent's own address

export default function AiAgentPage() {
  return (
    <>
      {/* The hosted agent's sign-in does not work inside the frame, so it can be opened in its own tab. */}
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-x-4 gap-y-1 border-b bg-card px-4 py-2 text-sm">
        <p className="text-muted-foreground">To sign in to the hosted AI Agent, open it in a new tab.</p>
        <a href={agentUrl} target="_blank" rel="noopener noreferrer" className="font-medium text-primary underline underline-offset-4">
          Open AI Agent
        </a>
      </div>
      <iframe
        src={agentUrl}
        title="AI Agent"
        referrerPolicy="no-referrer"
        sandbox="allow-scripts allow-same-origin allow-forms"
        className="min-h-0 w-full flex-1 bg-card"
      />
    </>
  )
}

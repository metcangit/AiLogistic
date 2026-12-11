const agentUrl = 'https://qlpu2heoudk22iokogmtpmoh.apps.metcan.io/websites/1/twitter?embed=1'

export default function AiAgentPage() {
  return (
    <iframe
      src={agentUrl}
      title="AI Agent"
      referrerPolicy="no-referrer"
      sandbox="allow-scripts allow-same-origin allow-forms"
      className="min-h-0 w-full flex-1 bg-card"
    />
  )
}

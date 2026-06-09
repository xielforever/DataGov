param(
  [string]$ApiBase = "http://127.0.0.1:8080/api/v1",
  [string]$Username = $(if ($env:DATAGOV_BOOTSTRAP_ADMIN_USERNAME) { $env:DATAGOV_BOOTSTRAP_ADMIN_USERNAME } else { "admin" }),
  [string]$Password = $env:DATAGOV_BOOTSTRAP_ADMIN_PASSWORD
)

$ErrorActionPreference = "Stop"

function Invoke-Api {
  param(
    [string]$Method,
    [string]$Path,
    [object]$Body = $null,
    [string]$Token = ""
  )

  $headers = @{
    "Content-Type" = "application/json"
  }
  if ($Token) {
    $headers["Authorization"] = "Bearer $Token"
  }

  $parameters = @{
    Method = $Method
    Uri = "$ApiBase$Path"
    Headers = $headers
  }

  if ($null -ne $Body) {
    $parameters.Body = ($Body | ConvertTo-Json -Depth 20)
  }

  Invoke-RestMethod @parameters
}

function Assert-Success {
  param(
    [string]$Name,
    [object]$Response
  )

  if ($Response.code -ne 0) {
    throw "$Name failed: code=$($Response.code), message=$($Response.message)"
  }
  Write-Output "ok - $Name"
}

Write-Output "DataGov API smoke target: $ApiBase"

$health = Invoke-Api -Method "GET" -Path "/health"
Assert-Success -Name "health" -Response $health

try {
  Invoke-Api -Method "GET" -Path "/metadata/data-sources" | Out-Null
  throw "metadata data sources without token unexpectedly succeeded"
} catch {
  $statusCode = $_.Exception.Response.StatusCode.value__
  if ($statusCode -ne 401) {
    throw
  }
  Write-Output "ok - unauthenticated guard"
}

if ([string]::IsNullOrWhiteSpace($Password)) {
  if ($env:DATAGOV_ENV -eq "production") {
    throw "Password is required in production. Pass -Password or set DATAGOV_BOOTSTRAP_ADMIN_PASSWORD in the current shell."
  }
  Write-Output "Password not provided; using backend development default password."
  $Password = "DataGov@123"
}

$login = Invoke-Api -Method "POST" -Path "/auth/login" -Body @{
  username = $Username
  password = $Password
  rememberMe = $false
}
Assert-Success -Name "auth login" -Response $login

$token = $login.data.token
if ([string]::IsNullOrWhiteSpace($token)) {
  throw "auth login did not return a token"
}

$me = Invoke-Api -Method "GET" -Path "/auth/me" -Token $token
Assert-Success -Name "auth me" -Response $me

$dataSources = Invoke-Api -Method "GET" -Path "/metadata/data-sources" -Token $token
Assert-Success -Name "metadata data sources" -Response $dataSources

$businessDomains = Invoke-Api -Method "GET" -Path "/business-domains" -Token $token
Assert-Success -Name "business domains" -Response $businessDomains

$assetCatalog = Invoke-Api -Method "GET" -Path "/assets/catalog" -Token $token
Assert-Success -Name "asset catalog" -Response $assetCatalog

$assetCatalogPage = Invoke-Api -Method "GET" -Path "/assets/catalog?page=1&pageSize=5&keyword=order&sortField=visitCount&sortOrder=desc" -Token $token
Assert-Success -Name "asset catalog pagination" -Response $assetCatalogPage
if ($assetCatalogPage.data.items.Count -eq 0) {
  throw "asset catalog pagination did not return any items"
}

if ($assetCatalog.data.Count -gt 0) {
  $assetId = $assetCatalog.data[0].id
  $assetDetail = Invoke-Api -Method "GET" -Path "/assets/catalog/$assetId/detail" -Token $token
  Assert-Success -Name "asset catalog detail" -Response $assetDetail
}

$assetLineage = Invoke-Api -Method "GET" -Path "/assets/lineage?center=dwd_order_detail" -Token $token
Assert-Success -Name "asset lineage" -Response $assetLineage

$scripts = Invoke-Api -Method "GET" -Path "/development/scripts" -Token $token
Assert-Success -Name "development scripts" -Response $scripts

$aiCapabilities = Invoke-Api -Method "GET" -Path "/ai/capabilities" -Token $token
Assert-Success -Name "ai capabilities" -Response $aiCapabilities

$aiTokenUsage = Invoke-Api -Method "GET" -Path "/ai/token-usage" -Token $token
Assert-Success -Name "ai token usage" -Response $aiTokenUsage

$aiTools = Invoke-Api -Method "GET" -Path "/ai/tools" -Token $token
Assert-Success -Name "ai tools" -Response $aiTools

$aiObservability = Invoke-Api -Method "GET" -Path "/ai/observability" -Token $token
Assert-Success -Name "ai observability" -Response $aiObservability

$approvals = Invoke-Api -Method "GET" -Path "/approvals" -Token $token
Assert-Success -Name "approvals" -Response $approvals

$permissions = Invoke-Api -Method "GET" -Path "/iam/permissions" -Token $token
Assert-Success -Name "iam permissions" -Response $permissions

$roles = Invoke-Api -Method "GET" -Path "/system/roles" -Token $token
Assert-Success -Name "system roles" -Response $roles

if ($roles.data.Count -gt 0) {
  $roleId = $roles.data[0].id
  $rolePermissions = Invoke-Api -Method "GET" -Path "/iam/roles/$roleId/permissions" -Token $token
  Assert-Success -Name "iam role permissions" -Response $rolePermissions
  $rolePermissionUpdate = Invoke-Api -Method "PUT" -Path "/iam/roles/$roleId/permissions" -Token $token -Body @{
    permissions = @($rolePermissions.data)
  }
  Assert-Success -Name "iam role permissions update" -Response $rolePermissionUpdate
}

$users = Invoke-Api -Method "GET" -Path "/system/users" -Token $token
Assert-Success -Name "system users" -Response $users

$orgs = Invoke-Api -Method "GET" -Path "/system/orgs" -Token $token
Assert-Success -Name "system orgs" -Response $orgs

$operationOverview = Invoke-Api -Method "GET" -Path "/system/operation-log-overview" -Token $token
Assert-Success -Name "system operation log overview" -Response $operationOverview

$operationEvents = Invoke-Api -Method "GET" -Path "/system/operation-log-events?risk=all&result=all" -Token $token
Assert-Success -Name "system operation log events" -Response $operationEvents

$operationExport = Invoke-Api -Method "POST" -Path "/system/operation-log-exports" -Token $token -Body @{ "name" = "smoke operation log export"; "scope" = "smoke current filter"; "format" = "CSV" }
Assert-Success -Name "system operation log export create" -Response $operationExport

$configOverview = Invoke-Api -Method "GET" -Path "/system/config-overview" -Token $token
Assert-Success -Name "system config overview" -Response $configOverview

$configParams = Invoke-Api -Method "GET" -Path "/system/config-params" -Token $token
Assert-Success -Name "system config params" -Response $configParams

if ($configParams.data.Count -gt 0) {
  $configParam = $configParams.data[0]
  $configParamUpdate = Invoke-Api -Method "POST" -Path "/system/config-params/$($configParam.id)/status" -Token $token -Body @{
    status = $configParam.status
  }
  Assert-Success -Name "system config param status" -Response $configParamUpdate
}

$runtimeSwitches = Invoke-Api -Method "GET" -Path "/system/runtime-switches" -Token $token
Assert-Success -Name "system runtime switches" -Response $runtimeSwitches

if ($runtimeSwitches.data.Count -gt 0) {
  $runtimeSwitch = $runtimeSwitches.data[0]
  $runtimeSwitchUpdate = Invoke-Api -Method "POST" -Path "/system/runtime-switches/$($runtimeSwitch.id)/status" -Token $token -Body @{
    status = $runtimeSwitch.status
  }
  Assert-Success -Name "system runtime switch status" -Response $runtimeSwitchUpdate
}

$configChanges = Invoke-Api -Method "GET" -Path "/system/config-changes" -Token $token
Assert-Success -Name "system config changes" -Response $configChanges

$notificationOverview = Invoke-Api -Method "GET" -Path "/system/notification-overview" -Token $token
Assert-Success -Name "system notification overview" -Response $notificationOverview

$notificationTemplates = Invoke-Api -Method "GET" -Path "/system/notification-templates" -Token $token
Assert-Success -Name "system notification templates" -Response $notificationTemplates

if ($notificationTemplates.data.Count -gt 0) {
  $notificationTemplate = $notificationTemplates.data[0]
  $notificationTemplateUpdate = Invoke-Api -Method "POST" -Path "/system/notification-templates/$($notificationTemplate.id)/status" -Token $token -Body @{
    status = $notificationTemplate.status
  }
  Assert-Success -Name "system notification template status" -Response $notificationTemplateUpdate
}

$notificationChannels = Invoke-Api -Method "GET" -Path "/system/notification-channels" -Token $token
Assert-Success -Name "system notification channels" -Response $notificationChannels

$notificationMessages = Invoke-Api -Method "GET" -Path "/system/notification-messages" -Token $token
Assert-Success -Name "system notification messages" -Response $notificationMessages

Write-Output "DataGov API smoke passed."

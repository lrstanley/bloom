// c
@description('the name')
param name string = 'app-${env}'
var n = 3
resource store 'Microsoft.Storage/storageAccounts@2023-01-01' = {
  name: toLower(name)
  tags: { on: true }
}
output id string = store.id

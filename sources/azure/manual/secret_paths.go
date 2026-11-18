package manual

// extensionSettingsPresencePaths returns the presence-flag paths for a VM
// extension's settings under prefix. Settings hold Custom Script
// commandToExecute and fileUris (often with SAS tokens); protectedSettings
// hold secrets by design. Paths walk every element of intermediate arrays.
func extensionSettingsPresencePaths(prefix string) []string {
	return []string{
		prefix + ".settings",
		prefix + ".protectedSettings",
	}
}

// batchPoolSecretPresencePaths are the Batch pool fields that carry commands,
// credentials or SAS URLs. Each is replaced with a presence flag. Links are
// built from the pool struct, not from these attributes.
var batchPoolSecretPresencePaths = []string{
	"properties.startTask.commandLine",
	"properties.startTask.environmentSettings.value",
	"properties.startTask.resourceFiles.httpUrl",
	"properties.startTask.resourceFiles.storageContainerUrl",
	"properties.startTask.containerSettings.registry.password",
	"properties.deploymentConfiguration.virtualMachineConfiguration.containerConfiguration.containerRegistries.password",
	"properties.deploymentConfiguration.virtualMachineConfiguration.extensions.settings",
	"properties.deploymentConfiguration.virtualMachineConfiguration.extensions.protectedSettings",
	"properties.mountConfiguration.azureBlobFileSystemConfiguration.accountKey",
	"properties.mountConfiguration.azureBlobFileSystemConfiguration.sasKey",
	"properties.mountConfiguration.azureFileShareConfiguration.accountKey",
	"properties.mountConfiguration.cifsMountConfiguration.password",
	"properties.userAccounts.password",
	"properties.userAccounts.linuxUserConfiguration.sshPrivateKey",
}

// fungible_asset is an example of how to create and transfer fungible assets
package main

import (
	"encoding/json"
	"fmt"

	"github.com/aptos-labs/aptos-go-sdk"
	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/aptos-labs/aptos-go-sdk/crypto"
)

const (
	testEd25519PrivateKey = "ed25519-priv-0xc5338cd251c22daa8c9c9cc94f498cc8a5c7e1d2e75287a5dda91096fe64efa5"
	rupeePublisherAddress = "0x978c213990c4833df71548df7ce49d54c759d6b6d932de22b24d56060b7af2aa"
)

// These come from fungible_asset.json
const (
	metadata       = "0x0572757065650100000000000000004033363535333945433143413143424639323233454637304442313631314139384146324138414146343944314542374243343131433131433339393735453634a9011f8b08000000000002ff5d8d310e83300c45779f02656f80b552872ebd048a90212e449424b2137afd26a85dbaf93fbfaf3f449c375cc880c79d9a5ba33847220507b1b8e02be975a73b0598d31a580a190cc080d632899018382b6305551f55f95a8ae42df9d991e87b4c411e5c06de8137038b4b555c538a726ddb12d73ce939ec2d56f3f2c249bee7f3d7d2c552c074d4e68ece7b2a59f264ddb9faa72bf8000da267f4da000000010572757065650000000300000000000000000000000000000000000000000000000000000000000000010e4170746f734672616d65776f726b00000000000000000000000000000000000000000000000000000000000000010b4170746f735374646c696200000000000000000000000000000000000000000000000000000000000000010a4d6f76655374646c696200"
	bytecode       = "0xa11ceb0b0a00000a0c01000e020e30033ecd01048b02060591029a0107ab03c30408ee074006ae08880110b609a9010adf0a120cf10af1020de20d0600000104010a011301160119011f0001080001030600010606000108060002060600020c0600020f02000315070100000418070001220b00022407010001000d0001000100020e02030001010102100405000101010211040600010101021207010001010103140109010001010104170a0b00010101051a0c0100010101011b040d000101010111040e00010101011c040f00010101021d041000010101001e120100010006200013000101010221141300010101022313160108010101022517180108010101051e19010001010100261b0100010005271c01000101010028120100010005281d010001010100290001000100002a011300010101002b1e01000100052c1f010001010105080f15101501060c0002060c0a0201080601060806010805010804010608040104010b07010900010a02010808070608060b070104080808080208080808010801010802010803010c080806080508040c080308020801080003060c050301050206050a02010809010b0a010900020b0a0109000501010306080305030305050504060c0505030406080205050303060801050303060c050103060802050105727570656509527570656552656673086d696e745f726566074d696e745265660e66756e6769626c655f61737365740c7472616e736665725f7265660b5472616e73666572526566086275726e5f726566074275726e526566106f626a5f7472616e736665725f726566066f626a6563740e6f626a5f657874656e645f72656609457874656e645265660a696e697469616c697a65136372656174655f6e616d65645f6f626a6563740e436f6e7374727563746f725265661367656e65726174655f657874656e645f7265661567656e65726174655f7472616e736665725f7265661864697361626c655f756e67617465645f7472616e73666572066f7074696f6e046e6f6e65064f7074696f6e06737472696e67047574663806537472696e67167072696d6172795f66756e6769626c655f73746f72652b6372656174655f7072696d6172795f73746f72655f656e61626c65645f66756e6769626c655f61737365741167656e65726174655f6d696e745f7265661167656e65726174655f6275726e5f7265660f67656e65726174655f7369676e6572046275726e067369676e65720a616464726573735f6f66156372656174655f6f626a6563745f61646472657373084d6574616461746111616464726573735f746f5f6f626a656374064f626a6563740869735f6f776e6572087472616e73666572117472616e736665725f776974685f726566046d696e740b696e69745f6d6f64756c650a66615f616464726573730a7365745f667265657a650f7365745f66726f7a656e5f666c6167978c213990c4833df71548df7ce49d54c759d6b6d932de22b24d56060b7af2aa00000000000000000000000000000000000000000000000000000000000000010a021413527570656573417265466f7254657374696e670a02060552757065650a02060552555045450a023635697066733a2f2f516d585342534c6f337744426e6133314d4c56784b4a356f424a486b676f444d7845676a527a39745044665a506e0a0201000520978c213990c4833df71548df7ce49d54c759d6b6d932de22b24d56060b7af2aa14636f6d70696c6174696f6e5f6d65746164617461090003322e3003322e34126170746f733a3a6d657461646174615f7631760101000000000000000b455f4e4f545f4f574e45522a43616c6c6572206973206e6f74206f776e6572206f6620746865206d65746164617461206f626a6563740109527570656552656673010301183078313a3a6f626a6563743a3a4f626a65637447726f7570010a66615f616464726573730101000002050208010508020708030908040b080500000000112b0b00070011010c010e0111020c020e0111030c030e0311040e01380007011106070211063102070311060704110611070e0111080e0111090e01110a0e01110b0c040e040c000b030b0212000c080b000b082d00020c000401001a190b00110d0c0307050c040e040700110e38010b033802041707050c050e050700110e2b0010000b010b021111020601000000000000002712000401001a1a0b00110d0c0407050c050e050700110e38010b043802041807050c060e060700110e2b0010010b010b020b031113020601000000000000002714000401001a190b00110d0c0307050c040e040700110e38010b033802041707050c050e050700110e2b0010020b010b02111502060100000000000000271600000001030b0011000217010000130607050c000e000700110e0218000401001a190b00110d0c0307050c040e040700110e38010b033802041707050c050e050700110e2b0010010b010b021119020601000000000000002700020001000000"
	TransferAmount = uint64(1_000)
	FundAmount     = uint64(1_000_000_000)
)

func example(networkConfig aptos.NetworkConfig) {
	// Create a client for Aptos
	client, err := aptos.NewClient(networkConfig)
	if err != nil {
		panic("Failed to create client:" + err.Error())
	}

	// Create a sender locally
	key := crypto.Ed25519PrivateKey{}
	err = key.FromHex(testEd25519PrivateKey)
	if err != nil {
		panic("Failed to decode Ed25519 private key:" + err.Error())
	}
	sender, err := aptos.NewAccountFromSigner(&key)
	if err != nil {
		panic("Failed to create sender:" + err.Error())
	}

	// Fund the sender with the faucet to create it on-chain
	println("SENDER: ", sender.Address.String())
	err = client.Fund(sender.Address, FundAmount)
	if err != nil {
		panic("Failed to fund sender:" + err.Error())
	}

	// Publish the package for FA
	metadataBytes, err := aptos.ParseHex(metadata)
	if err != nil {
		panic("Failed to parse metadata:" + err.Error())
	}
	bytecodeBytes, err := aptos.ParseHex(bytecode)
	if err != nil {
		panic("Failed to parse bytecode:" + err.Error())
	}
	payload, err := aptos.PublishPackagePayloadFromJsonFile(metadataBytes, [][]byte{bytecodeBytes})
	if err != nil {
		panic("Failed to create publish payload:" + err.Error())
	}
	response, err := client.BuildSignAndSubmitTransaction(sender, *payload)
	if err != nil {
		panic("Failed to build sign and submit publish transaction:" + err.Error())
	}
	waitResponse, err := client.WaitForTransaction(response.Hash)
	if err != nil {
		panic("Failed to wait for publish transaction:" + err.Error())
	}
	if !waitResponse.Success {
		responseStr, err := json.Marshal(response)
		if err != nil {
			panic("Failed to marshal failure response:" + err.Error())
		}
		panic(fmt.Sprintf("Failed to publish transaction %s", responseStr))
	}

	// Get the fungible asset address by view function
	rupeeModule := aptos.ModuleId{Address: sender.Address, Name: "rupee"}
	var noTypeTags []aptos.TypeTag
	viewResponse, err := client.View(&aptos.ViewPayload{
		Module:   rupeeModule,
		Function: "fa_address",
		ArgTypes: noTypeTags,
		Args:     [][]byte{},
	})
	if err != nil {
		panic("Failed to view fa address:" + err.Error())
	}
	viewStr, ok := viewResponse[0].(string)
	if !ok {
		panic("Failed to view fa address, not a string")
	}
	faMetadataAddress := &aptos.AccountAddress{}
	err = faMetadataAddress.ParseStringRelaxed(viewStr)
	if err != nil {
		panic("Failed to parse fa address:" + err.Error())
	}
	faClient, err := aptos.NewFungibleAssetClient(client, faMetadataAddress)
	if err != nil {
		panic("Failed to create fungible asset client:" + err.Error())
	}

	beforeBalance, err := faClient.PrimaryBalance(&sender.Address)
	if err != nil {
		panic("Failed to get balance:" + err.Error())
	}

	// Let's mint and transfer some coins
	amount, err := bcs.SerializeU64(FundAmount)
	if err != nil {
		panic("Failed to serialize amount:" + err.Error())
	}
	serializedSenderAddress, _ := bcs.Serialize(&sender.Address) // This can't fail
	response, err = client.BuildSignAndSubmitTransaction(sender, aptos.TransactionPayload{
		Payload: &aptos.EntryFunction{
			Module:   rupeeModule,
			Function: "mint",
			ArgTypes: noTypeTags,
			Args:     [][]byte{serializedSenderAddress, amount},
		},
	})
	if err != nil {
		panic("Failed to build sign and submit mint transaction:" + err.Error())
	}
	fmt.Printf("Submitted mint as: %s\n", response.Hash)
	_, err = client.WaitForTransaction(response.Hash)
	if err != nil {
		panic("Failed to wait for publish transaction:" + err.Error())
	}

	afterBalance, err := faClient.PrimaryBalance(&sender.Address)
	if err != nil {
		panic("Failed to get balance:" + err.Error())
	}

	fmt.Printf("Before mint: %d, after mint: %d\n", beforeBalance, afterBalance)

	receiver := &aptos.AccountAddress{}
	err = receiver.ParseStringRelaxed("0xCAFE")
	if err != nil {
		panic("Failed to parse receiver address:" + err.Error())
	}

	// Transfer some to 0xCAFE
	receiverBeforeBalance, err := faClient.PrimaryBalance(receiver)
	if err != nil {
		panic("Failed to get balance:" + err.Error())
	}
	transferTxn, err := faClient.TransferPrimaryStore(sender, *receiver, TransferAmount)
	if err != nil {
		panic("Failed to create primary store transfer transaction:" + err.Error())
	}
	response, err = client.SubmitTransaction(transferTxn)
	if err != nil {
		panic("Failed to submit transaction:" + err.Error())
	}
	fmt.Printf("Submitted transfer as: %s\n", response.Hash)
	err = client.PollForTransactions([]string{response.Hash})
	if err != nil {
		panic("Failed to wait for transaction:" + err.Error())
	}
	receiverAfterBalance, err := faClient.PrimaryBalance(receiver)
	if err != nil {
		panic("Failed to get store balance:" + err.Error())
	}

	fmt.Printf("Receiver Before transfer: %d, after transfer: %d\n", receiverBeforeBalance, receiverAfterBalance)

	// Now run a script version
	fmt.Printf("\n== Now running script version ==\n")
	runScript(client, sender, receiver, faMetadataAddress)

	receiverAfterAfterBalance, err := faClient.PrimaryBalance(receiver)
	if err != nil {
		panic("Failed to get store balance:" + err.Error())
	}
	fmt.Printf("After Script: Receiver Before transfer: %d, after transfer: %d\n", receiverAfterBalance, receiverAfterAfterBalance)
}

const TransferScript = "0xa11ceb0b0700000a0701000a020a0a03141a042e040532240756870108dd01200000000100020003000403050701000102060b0003070304010801000803060001010903050001040a07050108010002030204060c050503010b000108010108010105010b0001090000010104060c0b000109000503076163636f756e740d6170746f735f6163636f756e740e66756e6769626c655f6173736574066f626a656374167072696d6172795f66756e6769626c655f73746f7265064f626a656374084d6574616461746111616464726573735f746f5f6f626a656374096578697374735f61740e6372656174655f6163636f756e74087472616e7366657200000000000000000000000000000000000000000000000000000000000000010000010f0b0138000c040a0211012004090a0211020b000b040b020b03380102"

func runScript(client *aptos.Client, alice *aptos.Account, bob *aptos.AccountAddress, faMetadataAddress *aptos.AccountAddress) {
	scriptBytes, err := aptos.ParseHex(TransferScript)
	if err != nil {
		panic("Failed to parse script:" + err.Error())
	}

	// 1. Build transaction
	rawTxn, err := client.BuildTransaction(
		alice.AccountAddress(), aptos.TransactionPayload{
			Payload: &aptos.Script{
				Code:     scriptBytes,
				ArgTypes: []aptos.TypeTag{},
				Args: []aptos.ScriptArgument{
					{Variant: aptos.ScriptArgumentAddress, Value: *faMetadataAddress},
					{Variant: aptos.ScriptArgumentAddress, Value: *bob},
					{Variant: aptos.ScriptArgumentU64, Value: TransferAmount},
				},
			},
		},
	)
	if err != nil {
		panic("Failed to build transaction:" + err.Error())
	}

	// 2. Simulate transaction (optional)
	// This is useful for understanding how much the transaction will cost
	// and to ensure that the transaction is valid before sending it to the network
	// This is optional, but recommended
	simulationResult, err := client.SimulateTransaction(rawTxn, alice)
	if err != nil {
		panic("Failed to simulate transaction:" + err.Error())
	}
	fmt.Printf("\n=== Simulation ===\n")
	fmt.Printf("Gas unit price: %d\n", simulationResult[0].GasUnitPrice)
	fmt.Printf("Gas used: %d\n", simulationResult[0].GasUsed)
	fmt.Printf("Total gas fee: %d\n", simulationResult[0].GasUsed*simulationResult[0].GasUnitPrice)
	fmt.Printf("Status: %s\n", simulationResult[0].VmStatus)

	// 3. Sign transaction
	signedTxn, err := rawTxn.SignedTransaction(alice)
	if err != nil {
		panic("Failed to sign transaction:" + err.Error())
	}

	// 4. Submit transaction
	submitResult, err := client.SubmitTransaction(signedTxn)
	if err != nil {
		panic("Failed to submit transaction:" + err.Error())
	}
	txnHash := submitResult.Hash

	// 5. Wait for the transaction to complete
	_, err = client.WaitForTransaction(txnHash)
	if err != nil {
		panic("Failed to wait for transaction:" + err.Error())
	}
}

// main This example shows how to create and transfer fungible assets
func main() {
	example(aptos.DevnetConfig)
}

// Package sponsored provides utilities for gas-sponsored (fee payer) transactions.
//
// Sponsored transactions allow a third party (the sponsor) to pay gas fees on behalf
// of the transaction sender. This enables gasless experiences for end users.
//
// # Basic Usage
//
// For a simple sponsored transaction:
//
//	result, _ := sponsored.SignAndSubmitSponsoredTransaction(ctx, client, sender, sponsor, payload)
//
// If the sender and the sponsor sign separately:
//
//	// Sender creates and signs the transaction
//	txn, _ := sponsored.BuildFeePayerTransaction(ctx, client, sender.Address(), sponsorAddr, payload)
//	signingMsg, _ := txn.SigningMessage()
//	senderAuth, _ := sender.Sign(signingMsg)
//
//	// Sponsor signs (could be on different server)
//	sponsorAuth, _ := sponsor.Sign(signingMsg)
//
//	// Combine signatures and submit
//	signedTxn, _ := txn.Sign(senderAuth, nil, sponsorAuth)
//	result, _ := client.SubmitTransaction(ctx, signedTxn)
//
// # Gas Station Integration
//
// For integrating with a gas station service:
//
//	gasStation := sponsored.NewGasStation(gasStationURL, apiKey)
//
//	// Get sponsor signature for a transaction
//	sponsorSig, _ := gasStation.SponsorTransaction(ctx, rawTxn, senderAuth)
//
// See the examples directory for complete working examples.
package sponsored

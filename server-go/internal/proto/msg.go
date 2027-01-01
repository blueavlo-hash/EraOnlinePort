// Package proto defines the Era Online binary network protocol.
//
// Pre-auth packet format (handshake only, TLS provides integrity):
//
//	[uint16 type][uint16 payload_len][payload bytes]  — overhead: 4 bytes
//
// Authenticated packet format (post-login):
//
//	[uint32 seq][uint16 type][uint16 payload_len][payload bytes][16-byte HMAC]  — overhead: 24 bytes
//
// All integers big-endian. Strings: uint16 byte-length + UTF-8 bytes.
package proto

// MsgType constants (all protocol message IDs).
const (
	// Handshake (pre-auth)
	//
	// Client attestation flow (runs before AUTH_LOGIN/REGISTER):
	//   1. Server sends SERVER_HELLO: version:u16, server_nonce[16], client_challenge[16]
	//   2. Client sends CLIENT_HELLO: client_nonce[16], client_proof[16]
	//      client_proof = HMAC-SHA256(CLIENT_IDENTITY_SECRET, client_challenge || server_nonce)[0:16]
	//   3. Server verifies client_proof — if wrong, kicks with "client not recognized"
	//   4. (Then AUTH_LOGIN/REGISTER proceeds as before)
	//
	// This rejects any client that doesn't embed the CLIENT_IDENTITY_SECRET,
	// making generic bots and packet injectors unable to reach the auth layer.
	MsgServerHello  uint16 = 0x0001 // S→C: version:u16, server_nonce:bytes[16], client_challenge:bytes[16]
	MsgClientHello  uint16 = 0x0002 // C→S: client_nonce:bytes[16], client_proof:bytes[16]
	MsgAuthLogin    uint16 = 0x0010 // C→S: username:str, password:str
	MsgAuthRegister uint16 = 0x0011 // C→S: username:str, password:str
	MsgAuthOK       uint16 = 0x0012 // S→C: session_id:str, session_key:bytes[16]
	MsgAuthFail     uint16 = 0x0013 // S→C: reason:str
	MsgAuthToken    uint16 = 0x0015 // C→S: token:str (launcher pre-auth token, replaces AUTH_LOGIN)

	// Client → Server (authenticated)
	MsgCMove         uint16 = 0x0100 // direction:u8 (1=N 2=E 3=S 4=W), seq:u16, from_map:u16, to_map:u16 (predicted)
	MsgCAttack       uint16 = 0x0101 // target_id:i32, skill_id:u8 (0=basic)
	MsgCFlee         uint16 = 0x010B // (no payload) — attempt to break combat
	MsgCUnstuck      uint16 = 0x010C // (no payload) — teleport to nearest walkable tile
	MsgCPickup       uint16 = 0x0102 // ground_item_id:i16
	MsgCDrop         uint16 = 0x0103 // slot:u8, amount:u16
	MsgCEquip        uint16 = 0x0104 // slot:u8
	MsgCUnequip      uint16 = 0x0105 // slot:u8
	MsgCUseItem      uint16 = 0x0106 // slot:u8
	MsgCMoveItem     uint16 = 0x010D // from:u8, to:u8, amount:u16 (0 = all)
	MsgCSortBag      uint16 = 0x010E // (no payload)
	MsgCCastSpell    uint16 = 0x0107 // u8 spell_id, i32 target_id, i16 tx, i16 ty
	MsgCChat         uint16 = 0x0108 // message:str
	MsgCUseSkill     uint16 = 0x0109 // u8 skill_id (1-28), i16 tile_x, i16 tile_y
	MsgCBuySpell     uint16 = 0x010A // i32 npc_id, u8 spell_id
	MsgCLearnAbility uint16 = 0x0142 // u8 ability_id
	MsgCSaveHotbar   uint16 = 0x0147 // u8 count (≤10), count×(u8 slot, u8 type, u8 id)
	MsgCPing         uint16 = 0x01FF // timestamp_ms:i64

	// Server → Client (authenticated)
	MsgSWorldState  uint16 = 0x0200 // map_id:i32, x:i16, y:i16
	MsgSMoveChar    uint16 = 0x0201 // char_id:i32, x:i16, y:i16, heading:u8
	MsgSSetChar     uint16 = 0x0202 // char_id:i32, body:i16, head:i16, weapon:i16, shield:i16, x:i16, y:i16, heading:u8, hp:i16, max_hp:i16, name:str
	MsgSRemoveChar  uint16 = 0x0203 // char_id:i32
	MsgSInventory   uint16 = 0x0204 // count:u8, count×(slot:u8, obj_index:i16, amount:u16, equipped:u8)
	MsgSEquipChange uint16 = 0x0205 // slot:u8, obj_index:i16, amount:u16
	MsgSStats       uint16 = 0x0206 // level:u8, hp:i16, max_hp:i16, mp:i16, max_mp:i16, sta:i16, max_sta:i16, exp:i32, next_exp:i32, gold:i32
	MsgSHealth      uint16 = 0x0207 // hp:i16, mp:i16, sta:i16
	MsgSDamage      uint16 = 0x0208 // char_id:i32, damage:i16, evaded:u8
	MsgSChat        uint16 = 0x0209 // char_id:i32, chat_type:u8, message:str
	MsgSMapChange   uint16 = 0x020A // map_id:i32, x:i16, y:i16
	MsgSPlaySound   uint16 = 0x020B // sound_num:u8
	MsgSSetStats    uint16 = 0x020C // count:u16, count×(key:str, value:i32)
	MsgSMoveAck     uint16 = 0x020D // seq:u16, map_id:u16, x:i16, y:i16, heading:u8 — authoritative result of C_MOVE
	MsgSCombatState uint16 = 0x0220 // in_combat:u8, target_id:i32, swing_cd_ms:u16
	MsgSSwingReady  uint16 = 0x0221 // (no payload) — swing cooldown expired
	MsgSFleeResult  uint16 = 0x0222 // success:u8
	MsgSWork        uint16 = 0x0225 // id:i32, skill:u8 (0 = stopped), x:i16, y:i16 (the tile worked on)
	MsgSPrompt      uint16 = 0x0226 // kind:u8 (the skill), window_ms:u16: press now
	MsgCWorkHit     uint16 = 0x0227 // pos:u8, where the marker stood (crafting); ignored elsewhere
	MsgSCraftStart  uint16 = 0x0228 // recipe:i16, period_ms:u16, width:u8, n:u8, n x centre:u8
	MsgSCraftHit    uint16 = 0x0229 // blow:u8, points:u8 (0-100)
	MsgCCraft       uint16 = 0x022A // recipe:i16, gem:i16 (0 = none)
	MsgCChooseCraft uint16 = 0x022B // skill:u8
	MsgSCraftBook   uint16 = 0x022C // craft:u8, change_in_s:i32, count:u16, count x recipe:i16
	MsgCSalvage     uint16 = 0x022D // slot:u8
	MsgCMarket      uint16 = 0x0600 // op:u8, ... (market.go)
	MsgSMarket      uint16 = 0x0601 // kind:u8, ... (market.go)
	MsgSSwing       uint16 = 0x0224 // attacker:i32, target:i32 (0 = none), art:u8 (0 = the weapon in hand)

	MsgSPong        uint16 = 0x02FF // timestamp_ms:i64
	MsgSKick        uint16 = 0x0F00 // reason:str
	MsgSServerMsg   uint16 = 0x0F01 // message:str
	MsgSDeath       uint16 = 0x0F02 // killer_name:str

	// Character management
	MsgSCharList      uint16 = 0x0020 // count:u8, count×(name:str, level:u8, class_id:u8, body:i16, head:i16)
	MsgCSelectChar    uint16 = 0x0021 // name:str
	MsgCCreateChar    uint16 = 0x0022 // name:str, class_id:u8, head:i16, body:i16
	MsgSCreateResult  uint16 = 0x0023 // success:u8, reason:str
	MsgCDeleteChar    uint16 = 0x0024 // name:str
	MsgSDeleteResult  uint16 = 0x0025 // success:u8, reason:str

	// Shop / vendor
	MsgCShopOpen  uint16 = 0x0030 // i32 npc_instance_id
	MsgSShopList  uint16 = 0x0031 // str shop_name, u8 count, count×(i16 obj_index, i32 price, str name)
	MsgCBuy       uint16 = 0x0032 // i32 npc_instance_id, i16 obj_index, u16 amount
	MsgSBuyResult uint16 = 0x0033 // u8 success, str reason
	MsgCSell      uint16 = 0x0034 // i32 npc_instance_id, u8 inv_slot

	// Weather
	MsgSRainOn  uint16 = 0x0040 // (no payload)
	MsgSRainOff uint16 = 0x0041 // (no payload)

	// Ground items
	MsgSGroundItemAdd    uint16 = 0x0043 // id:i16, obj_index:i16, amount:u16, x:i16, y:i16
	MsgSGroundItemRemove uint16 = 0x0044 // id:i16
	MsgSCorpse           uint16 = 0x0045 // i16 x, i16 y, i16 grh_index

	// Bank
	MsgCBankOpen         uint16 = 0x0050 // i32 npc_instance_id
	MsgSBankContents     uint16 = 0x0051 // u8 count, count×(u8 slot, i16 obj_index, u16 amount), i32 gold
	MsgCBankDeposit      uint16 = 0x0052 // u8 inv_slot
	MsgCBankWithdraw     uint16 = 0x0053 // u8 bank_slot
	MsgCBankDepositGold  uint16 = 0x0054 // i32 amount
	MsgCBankWithdrawGold uint16 = 0x0055 // i32 amount

	// Trade
	MsgCTradeRequest  uint16 = 0x0060 // i32 target_char_id
	MsgSTrade         uint16 = 0x0061 // i32 from_char_id, str from_name
	MsgCTradeRespond  uint16 = 0x0062 // u8 accept
	MsgCTradeOffer    uint16 = 0x0063 // u8 inv_slot
	MsgCTradeRetract  uint16 = 0x0064 // u8 offer_slot
	MsgCTradeConfirm  uint16 = 0x0065 // (no payload)
	MsgCTradeCancel   uint16 = 0x0066 // (no payload)
	MsgSTradeState    uint16 = 0x0067 // u8 my_count, my×(i16,u16), u8 their_count, their×(i16,u16), u8 my_confirmed, u8 their_confirmed
	MsgSTradeComplete uint16 = 0x0068 // (no payload)
	MsgSTradeCancelled uint16 = 0x0069 // str reason

	// Quests
	MsgCQuestTalk     uint16 = 0x0070 // i32 npc_instance_id
	MsgSQuestOffer    uint16 = 0x0071 // see proto comment
	MsgCQuestAccept   uint16 = 0x0072 // u16 quest_id
	MsgCQuestTurnin   uint16 = 0x0073 // u16 quest_id
	MsgCQuestAbandon  uint16 = 0x0077 // u16 quest_id
	MsgSQuestUpdate   uint16 = 0x0074 // see sendQuestUpdate
	MsgSQuestComplete uint16 = 0x0075 // u16 quest_id, i32 reward_gold, i32 reward_xp
	MsgSQuestIndicators uint16 = 0x0076 // u16 count, count×(i32 npc_instance_id, str indicator)

	// Misc S→C
	MsgSRareDropNotify   uint16 = 0x0080 // str item_name, u8 rarity, i16 x, i16 y
	MsgSAchievementUnlock uint16 = 0x0081 // u16 achievement_id, str name, str desc, i32 gold, i32 xp
	MsgSBountyUpdate     uint16 = 0x0090 // i32 target_char_id, str target_name, i32 bounty_amount
	MsgCEnchant          uint16 = 0x00A0 // u8 item_slot, u8 material_slot
	MsgSEnchantResult    uint16 = 0x00A1 // u8 result, u8 new_level, str message
	MsgCLeaderboardReq   uint16 = 0x00B0 // u8 type
	MsgSLeaderboardData  uint16 = 0x00B1 // u8 type, u8 count, count×(str name, i32 score)
	MsgSWorldEventStart  uint16 = 0x00C0 // str event_name, str location_hint
	MsgSWorldEventEnd    uint16 = 0x00C1 // str event_name, str result_msg
	MsgSTitleUpdate      uint16 = 0x00D0 // i32 instance_id, str title
	MsgSTourneyStart     uint16 = 0x00E0 // i32 duration_sec, str prize_desc
	MsgSTourneyEnd       uint16 = 0x00E1 // u8 count, count×(str name, i32 score, i32 gold)
	MsgSTourneyScores    uint16 = 0x00E2 // u8 count, count×(str name, i32 score)
	MsgSLoginReward      uint16 = 0x00F0 // u8 streak_day, i32 gold_reward, str bonus_msg

	// Day/night
	MsgSTimeOfDay uint16 = 0x0100 // u16 minutes (0-1439)

	// Karma / alignment
	MsgSKarmaUpdate uint16 = 0x0400 // i32 karma, u8 alignment (0=neutral,1=lawful,2=chaotic)

	// Duel system
	MsgCDuelRequest   uint16 = 0x0500 // i32 target_id
	MsgSDuelChallenge uint16 = 0x0501 // i32 challenger_id, str challenger_name
	MsgCDuelRespond   uint16 = 0x0502 // u8 accept (1=yes)
	MsgSDuelStart     uint16 = 0x0503 // i32 opponent_id, str opponent_name
	MsgSDuelEnd       uint16 = 0x0504 // u8 result (0=lost,1=won,2=cancelled)
	MsgCDuelBet       uint16 = 0x0505 // i32 challenger_id, u8 side (0=challenger,1=target), i32 gold
	MsgSDuelBetAck    uint16 = 0x0506 // u8 success, str reason

	// Carry / throw
	MsgCCarryRequest uint16 = 0x0510 // i32 target_id
	MsgSCarryState   uint16 = 0x0511 // i32 carrier_id, i32 carried_id (both 0 = released)
	MsgCThrow        uint16 = 0x0512 // (no payload) — throw carried player
	MsgCDropCarried  uint16 = 0x0513 // (no payload) — escape from carrier

	// Bounty board
	MsgCBountyPost uint16 = 0x0520 // str target_name, i32 gold
	MsgCBountyList uint16 = 0x0521 // (no payload)
	MsgSBountyList uint16 = 0x0522 // u8 count, count×(str name, i32 bounty)

	// Pickpocket
	MsgCPickpocket       uint16 = 0x0530 // i32 target_id
	MsgSPickpocketResult uint16 = 0x0531 // u8 success, i32 gold_stolen

	// Disguise
	MsgSDisguiseState uint16 = 0x0540 // u8 disguised (self-only)

	// Signs / graffiti
	MsgCPlaceSign  uint16 = 0x0550 // str text (placed at player tile)
	MsgCReadSign   uint16 = 0x0551 // i16 x, i16 y
	MsgSSignContent uint16 = 0x0552 // str text, str placed_by
	MsgSSignAdd    uint16 = 0x0553 // i16 x, i16 y (sign exists here)
	MsgSSignRemove uint16 = 0x0554 // i16 x, i16 y

	// Marriage
	MsgCMarryPropose uint16 = 0x0570 // i32 target_id
	MsgSMarryRequest uint16 = 0x0571 // i32 from_id, str from_name
	MsgCMarryRespond uint16 = 0x0572 // u8 accept (1=yes)
	MsgSMarryResult  uint16 = 0x0573 // u8 success (1=married,2=divorced), str spouse_name

	// Arena / spectating
	MsgSSpectateState uint16 = 0x0580 // u8 spectating (1=on, 0=off)

	// Pets
	MsgCPet  uint16 = 0x0590 // u8 command, u8 which, str text (world/pets.go)
	// Factions, lands, wagons and robbery (world/realm.go)
	MsgCRealm uint16 = 0x0610 // op:u8, a:str, b:str, n:i32, m:i32
	MsgSRealm uint16 = 0x0611 // kind:u8, json:str

	MsgSPets uint16 = 0x0591 // u8 room, i32 npc_id, u8 count, count×(u16 species, str name, u8 level, u16 xp, u16 need, u16 hp, u16 max, u8 flags, u16 down_secs)

	// Faction
	MsgCPenance    uint16 = 0x0110 // str faction_name
	MsgSRepRefused uint16 = 0x0111 // str faction_name

	// Skills
	MsgSSkills        uint16 = 0x0210 // u8 count, count×(u8 slot, i16 level, i32 xp, i32 xp_needed)
	MsgSSkillRaise    uint16 = 0x0211 // u8 slot_1based, i16 new_level
	MsgSSkillProgress uint16 = 0x0212 // u8 skill_id, u16 duration_ms
	MsgSVitals        uint16 = 0x0213 // hunger:u8, thirst:u8
	MsgSSkillXP       uint16 = 0x0214 // u8 slot_1based, i32 current_xp, i32 xp_needed
	MsgSXPGain        uint16 = 0x0215 // i32 xp_gained
	MsgSLevelUp       uint16 = 0x0216 // u8 new_level

	// Magic
	MsgSSpellCast     uint16 = 0x0300 // i32 caster_id, u8 spell_id, i32 target_id, i16 tx, i16 ty
	MsgSSpellHit      uint16 = 0x0301 // i32 target_id, u8 spell_id, i16 damage, i16 heal, i16 mana_drain
	MsgSSpellChain    uint16 = 0x0302 // u8 spell_id, u8 count, count×i32 target_id
	MsgSStatusApplied uint16 = 0x0303 // i32 char_id, u8 status_id, u16 duration_ms
	MsgSStatusRemoved uint16 = 0x0304 // i32 char_id, u8 status_id
	MsgSSpellbook     uint16 = 0x0305 // u8 count, count×u8 spell_id
	MsgSSpellUnlock   uint16 = 0x0306 // u8 spell_id
	MsgSSpellShop     uint16 = 0x0307 // u8 count, count×(u8 spell_id, i16 price)

	// Abilities
	MsgSAbilityList    uint16 = 0x0140 // u8 count, count×u8 ability_id
	MsgSAbilityShop    uint16 = 0x0141 // u8 count, count×(u8 id, str name, u16 gold_cost, u8 req_level, u8 req_skill_id, u8 req_skill_val, u8 learned)
	MsgSAbilityLearned uint16 = 0x0143 // u8 ability_id
	MsgSAbilityFail    uint16 = 0x0144 // str reason
	MsgSProjectile     uint16 = 0x0145 // i32 caster_id, i32 target_id, u8 proj_type
	MsgSHotbar         uint16 = 0x0146 // u8 count, count×(u8 slot, u8 type, u8 id)
)

// Protocol framing constants.
const (
	ProtocolVersion  = 10
	NonceSize        = 16
	ChallengeSize    = 16 // Client attestation challenge size
	HMACSize         = 16   // Truncated HMAC-SHA256 (128-bit tag)
	PreAuthHdrSize   = 4    // u16 type + u16 len
	AuthHdrSize      = 8    // u32 seq + u16 type + u16 len
	FullPktOverhead  = 24   // AuthHdrSize + HMACSize
	MaxPayloadSize   = 65535
	PBKDF2Iterations = 1000

	// Auth limits
	AuthMaxAttempts    = 5
	AuthLockoutSeconds = 60
)

// RateLimit describes [tokens_per_sec, burst_capacity] for a message type.
type RateLimit struct {
	TokensPerSec float64
	Burst        float64
}

// RateLimits maps message type to its rate limit configuration.
var RateLimits = map[uint16]RateLimit{
	MsgCMove:         {15, 20},
	MsgCAttack:       {2, 4},
	MsgCUnstuck:      {0.1, 2},
	MsgCPickup:       {5, 10},
	MsgCDrop:         {5, 10},
	MsgCEquip:        {5, 10},
	MsgCUnequip:      {5, 10},
	MsgCUseItem:      {5, 10},
	MsgCCastSpell:    {2, 4},
	MsgCChat:         {2, 5},
	MsgCUseSkill:     {2, 4},
	MsgCPet:          {3, 6},
	MsgCRealm:        {4, 10},
	MsgCWorkHit:      {5, 8},
	MsgCCraft:        {2, 4},
	MsgCChooseCraft:  {1, 2},
	MsgCSalvage:      {2, 4},
	MsgCMarket:       {4, 10},
	MsgCBuySpell:     {1, 2},
	MsgCLearnAbility: {1, 2},
	MsgCFlee:         {1, 2},
	MsgCPing:         {1, 2},
	MsgCDuelRequest:  {1, 2},
	MsgCDuelRespond:  {1, 2},
	MsgCDuelBet:      {2, 4},
	MsgCCarryRequest: {2, 4},
	MsgCThrow:        {2, 4},
	MsgCDropCarried:  {4, 8},
	MsgCBountyPost:   {1, 2},
	MsgCBountyList:   {2, 4},
	MsgCPickpocket:   {1, 2},
	MsgCPlaceSign:    {1, 2},
	MsgCReadSign:     {4, 8},
	MsgCMarryPropose: {1, 2},
	MsgCMarryRespond: {1, 2},
}

// ChatType values for MsgSChat.
const (
	ChatNormal  uint8 = 0
	ChatSystem  uint8 = 1
	ChatGlobal  uint8 = 2
	ChatWhisper uint8 = 3
	ChatGM      uint8 = 4
)

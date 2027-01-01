package world

import (
	"fmt"
	"sort"
	"strings"

	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// Quest objective types.
const (
	QuestObjKill         = 0
	QuestObjGather       = 1
	QuestObjCraft        = 2
	QuestObjExplore      = 3
	QuestObjDeliver      = 4
	QuestObjKillSpecific = 5
	QuestObjCook         = 6
)

// QuestObjective is one step of a quest.
type QuestObjective struct {
	Label    string
	Required int
	Type     int
	Param    int    // explore: map_id
	ParamStr string // kill_specific: npc_name_contains; craft: action string
	ObjTypes []int  // gather: obj_type values to match in inventory
}

// QuestDef defines one quest. Mirrored from server_quests.gd.
type QuestDef struct {
	ID              int
	Name            string
	Desc            string
	GiverNameMatch  string // case-insensitive substring of NPC name
	TurninNameMatch string // may differ from giver
	Prereqs         []int  // all must be completed before this quest can be accepted
	LevelReq        int
	Objectives      []QuestObjective
	RewardGold      int
	RewardXP        int
	RewardItems     []QuestRewardItem
	FactionName     string
	FactionRep      int
	CompletionMsg   string
	Where           string // shown in the quest tracker
}

// QuestRewardItem is an item rewarded on quest completion.
type QuestRewardItem struct {
	ObjIndex int
	Amount   int
}

// questDefs is the master quest list. Mirrored from server_quests.gd.
var questDefs = []QuestDef{
	// -----------------------------------------------------------------------
	// Chain 1 — Mayor (tutorial chain)
	// -----------------------------------------------------------------------
	{
		ID: 1, Name: "A Warrior's Beginning",
		Desc:            "Welcome, adventurer! Chickens and snakes have overrun the field outside our west gate. Clear out five of them, and I will see you properly equipped.",
		GiverNameMatch:  "mayor",
		TurninNameMatch: "mayor",
		LevelReq:        1,
		Objectives:      []QuestObjective{{Label: "Defeat creatures", Required: 5, Type: QuestObjKill}},
		Where:           "Follow the street west, out of the gate and over the brown road.",
		RewardGold:      100, RewardXP: 200, RewardItems: []QuestRewardItem{{7, 1}, {286, 5}},
		FactionName: "haven", FactionRep: 75,
		CompletionMsg: "Well done! Take this axe and these bandages. You will need both.",
	},
	{
		ID: 21, Name: "A Hot Meal",
		Desc:            "Fighting is hungry work. Our cook keeps a camp fire on the green, just south of here. Say hello, and you will not leave empty-handed.",
		GiverNameMatch:  "mayor",
		TurninNameMatch: "cook",
		Prereqs:         []int{1},
		LevelReq:        1,
		Objectives:      []QuestObjective{{Label: "Speak to the cook", Required: 1, Type: QuestObjDeliver}},
		Where:           "The cook is by the camp fire at 944, 956. Walk west, then take the path down at 926, 950.",
		RewardGold:      20, RewardXP: 50, RewardItems: []QuestRewardItem{{117, 5}, {22, 2}},
		FactionName: "haven", FactionRep: 25,
		CompletionMsg: "The Mayor sent you? Here, have some meat. Talk to me again and I will teach you to cook it.",
	},
	{
		ID: 2, Name: "Gather Resources",
		Desc:            "Good work. Now learn to live off the land. Chop some wood with the axe I gave you and bring me five logs. Ore will do as well.",
		GiverNameMatch:  "mayor",
		TurninNameMatch: "mayor",
		Prereqs:         []int{1},
		LevelReq:        1,
		Objectives:      []QuestObjective{{Label: "Gather logs or ore", Required: 5, Type: QuestObjGather, ObjTypes: []int{32, 20}}},
		Where:           "Stand by the trees at the west gate and use Lumberjacking.",
		RewardGold:      50, RewardXP: 200, RewardItems: []QuestRewardItem{{306, 1}},
		FactionName: "haven", FactionRep: 75,
		CompletionMsg: "Excellent! Take this pickaxe. Our blacksmith always needs ore.",
	},
	{
		ID: 4, Name: "The Elder's Errand",
		Desc:            "Please take this letter to Master Blacksmith Aldric, in the north of the city. He must know of the danger approaching.",
		GiverNameMatch:  "mayor",
		TurninNameMatch: "master blacksmith",
		Prereqs:         []int{2},
		LevelReq:        2,
		Objectives:      []QuestObjective{{Label: "Deliver the letter to Aldric", Required: 1, Type: QuestObjDeliver}},
		Where:           "Aldric is by the forge at 938, 843, north of here near the arena.",
		RewardGold:      75, RewardXP: 300,
		FactionName: "haven", FactionRep: 50,
		CompletionMsg: "Thank you for the message. The Mayor was right to send you.",
	},
	{
		ID: 5, Name: "Clearing the Road",
		Desc:            "The roads are not safe. I need you to clear more creatures before the merchants can travel safely.",
		GiverNameMatch:  "mayor",
		TurninNameMatch: "mayor",
		Prereqs:         []int{4},
		LevelReq:        3,
		Objectives:      []QuestObjective{{Label: "Defeat creatures", Required: 20, Type: QuestObjKill}},
		Where:           "Snakes and spiderlings roam the woods west of the gate. Orcs and trolls are to the north-west.",
		RewardGold:      200, RewardXP: 400,
		FactionName: "haven", FactionRep: 100,
		CompletionMsg: "The roads are safer now. Thank you, adventurer.",
	},
	{
		ID: 6, Name: "The Ancient Threat",
		Desc:            "Ancient serpents have returned to the land. Slay five serpent men to protect the village.",
		GiverNameMatch:  "mayor",
		TurninNameMatch: "mayor",
		Prereqs:         []int{5},
		LevelReq:        5,
		Objectives:      []QuestObjective{{Label: "Kill serpent men", Required: 5, Type: QuestObjKillSpecific, ParamStr: "serpent"}},
		Where:           "Serpent men live far to the south, around 930, 1250. Be at least level 10.",
		RewardGold:      300, RewardXP: 600,
		FactionName: "haven", FactionRep: 150,
		CompletionMsg: "The ancient threat is no more. The village owes you a great debt.",
	},

	// -----------------------------------------------------------------------
	// Chain 2 — Master Blacksmith
	// -----------------------------------------------------------------------
	{
		ID: 7, Name: "Raw Materials",
		Desc:            "Ah, a fresh face. I am Master Blacksmith Aldric. Gather ten pieces of ore and prove you are worth teaching.",
		GiverNameMatch:  "master blacksmith",
		TurninNameMatch: "master blacksmith",
		LevelReq:        1,
		Objectives:      []QuestObjective{{Label: "Gather ore", Required: 10, Type: QuestObjGather, ObjTypes: []int{32}}},
		Where:           "There are rocks in the field outside the west gate. Carry a pickaxe and use Mining.",
		RewardGold:      80, RewardXP: 160,
		FactionName: "ironhaven", FactionRep: 100,
		CompletionMsg: "Good haul! Now let me show you what to do with all this ore.",
	},
	{
		ID: 8, Name: "Learning to Smelt",
		Desc:            "Every blacksmith must learn to smelt ore into steel. Smelt three batches for me.",
		GiverNameMatch:  "master blacksmith",
		TurninNameMatch: "master blacksmith",
		Prereqs:         []int{7},
		LevelReq:        2,
		Objectives:      []QuestObjective{{Label: "Smelt ore into steel", Required: 3, Type: QuestObjCraft, ParamStr: "smelt"}},
		Where:           "Use the forge next to Aldric, with ore in your pack.",
		RewardGold:      120, RewardXP: 240, RewardItems: []QuestRewardItem{{168, 1}},
		FactionName: "ironhaven", FactionRep: 150,
		CompletionMsg: "Fine steel! Now you are ready to forge real weapons.",
	},
	{
		ID: 9, Name: "First Weapon",
		Desc:            "Use the axe drawing I gave you to forge your first piece. It takes 20 steel, so keep smelting.",
		GiverNameMatch:  "master blacksmith",
		TurninNameMatch: "master blacksmith",
		Prereqs:         []int{8},
		LevelReq:        3,
		Objectives:      []QuestObjective{{Label: "Forge a weapon or armour", Required: 1, Type: QuestObjCraft, ParamStr: "forge"}},
		Where:           "Stand by the forge and anvil and use the drawing Aldric gave you.",
		RewardGold:      200, RewardXP: 300, RewardItems: []QuestRewardItem{{5, 1}},
		FactionName: "ironhaven", FactionRep: 175,
		CompletionMsg: "An excellent piece of work! You have the makings of a true smith.",
	},
	{
		ID: 10, Name: "Arming the Militia",
		Desc:            "The militia needs weapons. Forge five items from blueprints to equip them.",
		GiverNameMatch:  "master blacksmith",
		TurninNameMatch: "master blacksmith",
		Prereqs:         []int{9},
		LevelReq:        5,
		Objectives:      []QuestObjective{{Label: "Forge weapons or armour", Required: 5, Type: QuestObjCraft, ParamStr: "forge"}},
		Where:           "Any forge and anvil will do. Drawings are sold by blacksmiths.",
		RewardGold:      500, RewardXP: 800,
		FactionName: "ironhaven", FactionRep: 200,
		CompletionMsg: "The militia is armed and ready. You have done great service for this town.",
	},

	// -----------------------------------------------------------------------
	// Chain 3 — Cook
	// -----------------------------------------------------------------------
	{
		ID: 3, Name: "The Hungry Traveler",
		Desc:            "I could use some help in the kitchen. Show me you can cook.",
		GiverNameMatch:  "cook",
		TurninNameMatch: "cook",
		LevelReq:        1,
		Objectives:      []QuestObjective{{Label: "Cook food items", Required: 3, Type: QuestObjCook}},
		Where:           "Stand by the camp fire and use Cooking.",
		RewardGold:      75, RewardXP: 150,
		FactionName: "thornwall", FactionRep: 100,
		CompletionMsg: "Delicious! You have real talent in the kitchen.",
	},
	{
		ID: 11, Name: "Feed the Village",
		Desc:            "Winter is coming and the village needs food. Cook ten meals for the storeroom.",
		GiverNameMatch:  "cook",
		TurninNameMatch: "cook",
		Prereqs:         []int{3},
		LevelReq:        2,
		Objectives:      []QuestObjective{{Label: "Cook food for the village", Required: 10, Type: QuestObjCook}},
		Where:           "Any camp fire or stove will do. Chickens, pigs and deer drop meat.",
		RewardGold:      150, RewardXP: 250,
		FactionName: "thornwall", FactionRep: 150,
		CompletionMsg: "The village will eat well this winter, thanks to you!",
	},
	{
		ID: 12, Name: "Rare Catch",
		Desc:            "I need fresh fish for a special feast. Bring me five fish from the nearby waters.",
		GiverNameMatch:  "cook",
		TurninNameMatch: "cook",
		Prereqs:         []int{11},
		LevelReq:        3,
		Objectives:      []QuestObjective{{Label: "Gather fresh fish", Required: 5, Type: QuestObjGather, ObjTypes: []int{39}}},
		Where:           "Stand by any water with a fishing rod. Fishermen and merchants sell rods.",
		RewardGold:      100, RewardXP: 200,
		FactionName: "thornwall", FactionRep: 125,
		CompletionMsg: "What a wonderful catch! The feast will be remembered for years.",
	},

	// -----------------------------------------------------------------------
	// Chain 4 — Guard
	// -----------------------------------------------------------------------
	{
		ID: 13, Name: "Pest Control",
		Desc:            "Spiderlings have been terrorizing travellers on the road. Kill ten of them.",
		GiverNameMatch:  "guard",
		TurninNameMatch: "guard",
		LevelReq:        2,
		Objectives:      []QuestObjective{{Label: "Kill spiderlings", Required: 10, Type: QuestObjKillSpecific, ParamStr: "spider"}},
		Where:           "Spiderlings live in the woods west of the city, around 850, 940.",
		RewardGold:      120, RewardXP: 250,
		FactionName: "thornwall", FactionRep: 100,
		CompletionMsg: "Well done! The roads are safe again for now.",
	},
	{
		ID: 14, Name: "Into the Wilderness",
		Desc:            "We need scouts in the far western woods. Walk out there and report back.",
		GiverNameMatch:  "guard",
		TurninNameMatch: "guard",
		LevelReq:        1,
		Objectives:      []QuestObjective{{Label: "Scout the far western woods", Required: 1, Type: QuestObjExplore, Param: 48}},
		Where:           "Walk west from the gate until you pass 800 on the map.",
		RewardGold:      50, RewardXP: 100,
		FactionName: "thornwall", FactionRep: 75,
		CompletionMsg: "Good scouting! Now we know what lurks out there.",
	},
	{
		ID: 15, Name: "Big Game",
		Desc:            "Trolls have moved into the region. Take down five of them before they destroy the farmsteads.",
		GiverNameMatch:  "guard",
		TurninNameMatch: "guard",
		Prereqs:         []int{13, 14},
		LevelReq:        5,
		Objectives:      []QuestObjective{{Label: "Kill Trolls", Required: 5, Type: QuestObjKillSpecific, ParamStr: "troll"}},
		Where:           "Trolls live north-west of the city, around 835, 848.",
		RewardGold:      250, RewardXP: 500,
		FactionName: "thornwall", FactionRep: 175,
		CompletionMsg: "Those trolls won't be bothering anyone anymore. Exceptional work!",
	},
	{
		ID: 16, Name: "Ancient Ruins",
		Desc:            "Strange lights have been seen in the ancient ruins to the south-east. Scout the area.",
		GiverNameMatch:  "guard",
		TurninNameMatch: "guard",
		Prereqs:         []int{14},
		LevelReq:        3,
		Objectives:      []QuestObjective{{Label: "Explore the Ancient Ruins", Required: 1, Type: QuestObjExplore, Param: 14}},
		Where:           "The ruins are marked on your map. Go well armed.",
		RewardGold:      100, RewardXP: 200,
		FactionName: "thornwall", FactionRep: 100,
		CompletionMsg: "Those ruins are indeed dangerous. Good to have a full report.",
	},

	// -----------------------------------------------------------------------
	// Chain 5 — Merchant Tim
	// -----------------------------------------------------------------------
	{
		ID: 17, Name: "Supply Run",
		Desc:            "My lumber supply is depleted. Bring me five logs and I will make it worth your while.",
		GiverNameMatch:  "tim",
		TurninNameMatch: "tim",
		LevelReq:        1,
		Objectives:      []QuestObjective{{Label: "Gather logs", Required: 5, Type: QuestObjGather, ObjTypes: []int{20}}},
		Where:           "Chop trees with an axe, anywhere outside the walls.",
		RewardGold:      60, RewardXP: 120,
		FactionName: "haven", FactionRep: 75,
		CompletionMsg: "Perfect! That's exactly what I needed. Come back if you want more work.",
	},
	{
		ID: 18, Name: "Timber!",
		Desc:            "I need planks cut from logs for my workshop. Use the carpentry station to cut three batches.",
		GiverNameMatch:  "tim",
		TurninNameMatch: "tim",
		Prereqs:         []int{17},
		LevelReq:        2,
		Objectives:      []QuestObjective{{Label: "Cut logs into planks", Required: 3, Type: QuestObjCraft, ParamStr: "planks"}},
		Where:           "Carry a saw and logs, and choose Saw planks from the right-click menu.",
		RewardGold:      100, RewardXP: 200,
		FactionName: "haven", FactionRep: 100,
		CompletionMsg: "Good clean cuts! Those planks will build something fine.",
	},
	{
		ID: 19, Name: "Well Equipped",
		Desc:            "I need a reliable supply of ore for trade. Gather ten pieces and bring them here.",
		GiverNameMatch:  "tim",
		TurninNameMatch: "tim",
		Prereqs:         []int{17},
		LevelReq:        2,
		Objectives:      []QuestObjective{{Label: "Gather ore", Required: 10, Type: QuestObjGather, ObjTypes: []int{32}}},
		Where:           "Mine the rocks outside the walls with a pickaxe.",
		RewardGold:      150, RewardXP: 250,
		FactionName: "haven", FactionRep: 125,
		CompletionMsg: "Excellent stock! The trade caravans will be pleased.",
	},

	// -----------------------------------------------------------------------
	// Chain 6 — Sylvara the Spell Merchant
	// -----------------------------------------------------------------------
	{
		ID: 20, Name: "Magical Aptitude",
		Desc:            "You found me all the way out here — good. The air elementals in the ancient ruins are a danger to all. Slay three and I will teach you something priceless.",
		GiverNameMatch:  "sylvara",
		TurninNameMatch: "sylvara",
		LevelReq:        4,
		Objectives:      []QuestObjective{{Label: "Kill Elementals", Required: 3, Type: QuestObjKillSpecific, ParamStr: "elemental"}},
		Where:           "Air elementals are marked on your map. Go in company: they hit hard.",
		RewardGold:      200, RewardXP: 400,
		FactionName: "sealport", FactionRep: 150,
		CompletionMsg: "Impressive! You have proven yourself worthy of learning the higher arts.",
	},
	// -----------------------------------------------------------------------
	// The guilds
	// -----------------------------------------------------------------------
	{
		ID: 22, Name: "Proving Grounds",
		Desc:            "Talk is cheap. Orc warriors raid the roads north of the city. Bring down eight, and the Warriors Guild will know your name.",
		GiverNameMatch:  "warrior guildmaster",
		TurninNameMatch: "warrior guildmaster",
		LevelReq:        8,
		Objectives:      []QuestObjective{{Label: "Kill orc warriors", Required: 8, Type: QuestObjKillSpecific, ParamStr: "orc warrior"}},
		Where:           "They are marked on your map.",
		RewardGold:      250, RewardXP: 700, RewardItems: []QuestRewardItem{{408, 2}},
		CompletionMsg: "You fight like one of us. Take these, you will need them.",
	},
	{
		ID: 23, Name: "Hold the Line",
		Desc:            "Orc shamans give the raiders their courage. End three of them, and the raids end too.",
		GiverNameMatch:  "paladin guildmaster",
		TurninNameMatch: "paladin guildmaster",
		LevelReq:        18,
		Objectives:      []QuestObjective{{Label: "Kill orc shamans", Required: 3, Type: QuestObjKillSpecific, ParamStr: "orc shaman"}},
		Where:           "Shamans strike hard. Bring healing potions, or a friend.",
		RewardGold:      500, RewardXP: 1500, RewardItems: []QuestRewardItem{{409, 2}},
		CompletionMsg: "The line holds. The city owes you its sleep.",
	},
	{
		ID: 24, Name: "The Hunter's Eye",
		Desc:            "A hunter takes what the woods can spare. Bring down four deer, and keep the hides: a tailor pays well.",
		GiverNameMatch:  "hunter guildmaster",
		TurninNameMatch: "hunter guildmaster",
		LevelReq:        4,
		Objectives:      []QuestObjective{{Label: "Kill deer", Required: 4, Type: QuestObjKillSpecific, ParamStr: "deer"}},
		Where:           "Deer graze in the woods outside the city.",
		RewardGold:      120, RewardXP: 350, RewardItems: []QuestRewardItem{{286, 10}},
		CompletionMsg: "Clean work. The woods will not mind you.",
	},
	{
		ID: 25, Name: "Wolf Moon",
		Desc:            "Something walks the woods on two legs when the moon is up. Hunt down two werewolves.",
		GiverNameMatch:  "hunter guildmaster",
		TurninNameMatch: "hunter guildmaster",
		Prereqs:         []int{24},
		LevelReq:        16,
		Objectives:      []QuestObjective{{Label: "Kill werewolves", Required: 2, Type: QuestObjKillSpecific, ParamStr: "warewolf"}},
		Where:           "Werewolves are marked on your map. They are far away and fast.",
		RewardGold:      450, RewardXP: 1200,
		CompletionMsg: "So the tales were true. You have a steady hand.",
	},
	{
		ID: 26, Name: "Herbs for the Tower",
		Desc:            "Our shelves are bare. Pick eight herbs of any kind, and I will give you what you need to brew your own.",
		GiverNameMatch:  "mage guildmaster",
		TurninNameMatch: "mage guildmaster",
		LevelReq:        1,
		Objectives:      []QuestObjective{{Label: "Gather herbs", Required: 8, Type: QuestObjGather, ObjTypes: []int{57}}},
		Where:           "Herbs grow in the grass and woods outside the walls. Click one to pick it.",
		RewardGold:      60, RewardXP: 200, RewardItems: []QuestRewardItem{{405, 1}, {404, 10}},
		CompletionMsg: "Fresh and well cut. Here: a mortar, a pestle and some vials.",
	},
	{
		ID: 27, Name: "First Brew",
		Desc:            "Now make something of it. Brew two batches of anything that does not explode.",
		GiverNameMatch:  "mage guildmaster",
		TurninNameMatch: "mage guildmaster",
		Prereqs:         []int{26},
		LevelReq:        1,
		Objectives:      []QuestObjective{{Label: "Brew potions", Required: 2, Type: QuestObjCraft, ParamStr: "brew"}},
		Where:           "Stand by a fire with your mortar and pestle, and press B. Meadow sage makes healing potions.",
		RewardGold:      120, RewardXP: 300, RewardItems: []QuestRewardItem{{426, 1}},
		CompletionMsg: "Drinkable! Take this formula. Mana will serve you well.",
	},
	{
		ID: 28, Name: "Grave Matters",
		Desc:            "The dead are restless, and it is not my doing this time. Put six skeletons back to sleep.",
		GiverNameMatch:  "necromancer guildmaster",
		TurninNameMatch: "necromancer guildmaster",
		LevelReq:        6,
		Objectives:      []QuestObjective{{Label: "Kill skeletons", Required: 6, Type: QuestObjKillSpecific, ParamStr: "skeleton"}},
		Where:           "Skeletons are marked on your map.",
		RewardGold:      180, RewardXP: 500, RewardItems: []QuestRewardItem{{410, 2}},
		CompletionMsg: "Quiet again. How dull. How restful.",
	},
	{
		ID: 29, Name: "Mercy for the Dead",
		Desc:            "Zombies were people once. Give five of them peace.",
		GiverNameMatch:  "cleric guildmaster",
		TurninNameMatch: "cleric guildmaster",
		LevelReq:        18,
		Objectives:      []QuestObjective{{Label: "Kill zombies", Required: 5, Type: QuestObjKillSpecific, ParamStr: "zombie"}},
		Where:           "Zombies are slow, but hard to put down.",
		RewardGold:      450, RewardXP: 1300, RewardItems: []QuestRewardItem{{409, 2}},
		CompletionMsg: "May they rest. And may you.",
	},
	{
		ID: 30, Name: "Letters of Credit",
		Desc:            "A merchant who carries all their gold is a robbery waiting to happen. Take this letter to the banker, and ask about the market while you are there.",
		GiverNameMatch:  "merchant guildmaster",
		TurninNameMatch: "banker",
		LevelReq:        1,
		Objectives:      []QuestObjective{{Label: "Take the letter to a banker", Required: 1, Type: QuestObjDeliver}},
		Where:           "The bank is at 934, 937, north-west of the fountain square.",
		RewardGold:      80, RewardXP: 150,
		CompletionMsg: "Ah, from the guild. You can store your things with me, and buy and sell on the market.",
	},
	{
		ID: 31, Name: "Cloth on the Loom",
		Desc:            "Good cloth starts with a good hide. Prepare three batches for the guild.",
		GiverNameMatch:  "tailor guildmaster",
		TurninNameMatch: "tailor guildmaster",
		LevelReq:        2,
		Objectives:      []QuestObjective{{Label: "Prepare cloth", Required: 3, Type: QuestObjCraft, ParamStr: "cloth"}},
		Where:           "Carry a sewing kit and hides, and choose Prepare cloth from the right-click menu.",
		RewardGold:      120, RewardXP: 250, RewardItems: []QuestRewardItem{{149, 1}},
		CompletionMsg: "Even weave, no holes. You have the fingers for it.",
	},
	{
		ID: 32, Name: "News for the Tavern",
		Desc:            "I have a new song, and the innkeeper must hear of it before the crowd does. Would you run ahead?",
		GiverNameMatch:  "bard guildmaster",
		TurninNameMatch: "innkeeper",
		LevelReq:        1,
		Objectives:      []QuestObjective{{Label: "Tell the innkeeper", Required: 1, Type: QuestObjDeliver}},
		Where:           "The tavern is at 931, 853, in the north of the city.",
		RewardGold:      60, RewardXP: 120, RewardItems: []QuestRewardItem{{22, 2}},
		CompletionMsg: "A new song? About time. Here, something for the road.",
	},
	{
		ID: 33, Name: "Fresh Off the Boat",
		Desc:            "Salt meat, salt meat, salt meat. Bring this old sailor eight fish, and make it quick.",
		GiverNameMatch:  "sailor guildmaster",
		TurninNameMatch: "sailor guildmaster",
		LevelReq:        2,
		Objectives:      []QuestObjective{{Label: "Bring fish", Required: 8, Type: QuestObjGather, ObjTypes: []int{39}}},
		Where:           "Fish from any shore. Press SPACE when one bites.",
		RewardGold:      140, RewardXP: 300,
		CompletionMsg: "Now that is a smell I have missed.",
	},
	{
		ID: 34, Name: "Honour Among Thieves",
		Desc:            "Bandits give honest thieves a bad name. See to six of them. I was never here.",
		GiverNameMatch:  "thief guildmaster",
		TurninNameMatch: "thief guildmaster",
		LevelReq:        7,
		Objectives:      []QuestObjective{{Label: "Kill bandits", Required: 6, Type: QuestObjKillSpecific, ParamStr: "bandit"}},
		Where:           "Bandits are marked on your map.",
		RewardGold:      260, RewardXP: 550, RewardItems: []QuestRewardItem{{414, 2}},
		CompletionMsg: "Bandits? What bandits? Here is nothing, for nothing.",
	},
	{
		ID: 35, Name: "A Friend for the Road",
		Desc:            "Anybody can buy a horse. Making a friend is another matter. Walk up to a chicken, slowly, and see if it will have you.",
		GiverNameMatch:  "stable keeper",
		TurninNameMatch: "stable keeper",
		LevelReq:        1,
		Objectives:      []QuestObjective{{Label: "Tame an animal", Required: 1, Type: QuestObjCraft, ParamStr: "tame"}},
		Where:           "Right-click a chicken and choose Tame. Try again if it shies away.",
		RewardGold:      100, RewardXP: 250, RewardItems: []QuestRewardItem{{99, 10}},
		CompletionMsg: "Look at that, it likes you! Have some carrots. Feed it, name it, look after it.",
	},
}

// questDefByID returns a quest definition by ID.
func questDefByID(id int) *QuestDef {
	for i := range questDefs {
		if questDefs[i].ID == id {
			return &questDefs[i]
		}
	}
	return nil
}

// questsForNPCByName returns quests where this NPC is the giver or turn-in target,
// matching by case-insensitive substring of the NPC name.
func questsForNPCByName(npcName string) []*QuestDef {
	nameLower := strings.ToLower(npcName)
	var out []*QuestDef
	for i := range questDefs {
		qd := &questDefs[i]
		giver := strings.ToLower(qd.GiverNameMatch)
		turnin := strings.ToLower(qd.TurninNameMatch)
		if (giver != "" && strings.Contains(nameLower, giver)) ||
			(turnin != "" && strings.Contains(nameLower, turnin)) {
			out = append(out, qd)
		}
	}
	return out
}

func (w *World) handleQuestTalk(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	npcID, err := r.ReadI32()
	if err != nil {
		return
	}
	npc := w.npcInReach(p, npcID)
	if npc == nil {
		w.say(p, "They are too far away.")
		return
	}

	nameLower := strings.ToLower(npc.Def.Name)

	npcIsGiver := func(qd *QuestDef) bool {
		m := strings.ToLower(qd.GiverNameMatch)
		return m != "" && strings.Contains(nameLower, m)
	}
	npcIsTurnin := func(qd *QuestDef) bool {
		m := strings.ToLower(qd.TurninNameMatch)
		return m != "" && strings.Contains(nameLower, m)
	}

	// First what can be handed in here, then what is new, then how the rest stands.
	for _, id := range p.activeQuestIDs() {
		if qd := questDefByID(id); qd != nil && npcIsTurnin(qd) && w.questCanTurnIn(p, qd) {
			w.sendQuestOffer(p, npc, qd, true)
			return
		}
	}
	tooYoung := 0
	for i := range questDefs {
		qd := &questDefs[i]
		if !npcIsGiver(qd) || p.hasActiveQuest(qd.ID) || p.hasCompletedQuest(qd.ID) || !p.hasAllPrereqsComplete(qd.Prereqs) {
			continue
		}
		if p.Level < qd.LevelReq {
			if tooYoung == 0 || qd.LevelReq < tooYoung {
				tooYoung = qd.LevelReq
			}
			continue
		}
		w.sendQuestOffer(p, npc, qd, false)
		return
	}
	told := false
	for _, id := range p.activeQuestIDs() {
		if qd := questDefByID(id); qd != nil && (npcIsGiver(qd) || npcIsTurnin(qd)) {
			w.say(p, "["+qd.Name+"] "+w.questProgressStr(p, qd))
			told = true
		}
	}
	switch {
	case told:
	case tooYoung > 0:
		w.say(p, fmt.Sprintf("%s will have work for you at level %d.", npc.Def.Name, tooYoung))
	default:
		w.say(p, npc.Def.Name+" has nothing for you.")
	}
}

// activeQuestIDs in a fixed order, so the same one always comes first.
func (p *Player) activeQuestIDs() []int {
	ids := make([]int, 0, len(p.ActiveQuests))
	for id := range p.ActiveQuests {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

func (w *World) sendQuestOffer(p *Player, npc *NPC, qd *QuestDef, isTurnin bool) {
	mode := uint8(0)
	if isTurnin {
		mode = 1
	}

	wr := proto.NewWriter(256)
	wr.WriteU8(mode)
	wr.WriteU16(uint16(qd.ID))
	wr.WriteStr(npc.Def.Name)
	wr.WriteStr(qd.Name)
	wr.WriteStr(qd.Desc)

	wr.WriteU8(uint8(len(qd.Objectives)))
	for _, obj := range qd.Objectives {
		wr.WriteStr(obj.Label)
		wr.WriteU16(uint16(obj.Required))
		wr.WriteU8(uint8(obj.Type))
	}
	wr.WriteI32(int32(qd.RewardGold))
	wr.WriteI32(int32(qd.RewardXP))
	wr.WriteU8(uint8(len(qd.RewardItems)))
	for _, item := range qd.RewardItems {
		wr.WriteI16(int16(item.ObjIndex))
		wr.WriteU16(uint16(item.Amount))
		obj := w.gameData.GetObject(item.ObjIndex)
		name := ""
		if obj != nil {
			name = obj.Name
		}
		wr.WriteStr(name)
	}
	w.sendTo(p, proto.MsgSQuestOffer, wr.Bytes())
}

func (w *World) handleQuestAccept(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	questID, err := r.ReadU16()
	if err != nil {
		return
	}
	qd := questDefByID(int(questID))
	if qd == nil {
		return
	}

	if !p.hasAllPrereqsComplete(qd.Prereqs) {
		w.sendTo(p, proto.MsgSServerMsg, buildServerMsg("You must complete the required quests first."))
		return
	}
	if p.hasActiveQuest(qd.ID) || p.hasCompletedQuest(qd.ID) {
		return
	}

	if p.Level < qd.LevelReq {
		w.say(p, fmt.Sprintf("You must be level %d for that.", qd.LevelReq))
		return
	}
	p.ActiveQuests[int(questID)] = make(map[int]int) // objective index → progress
	w.sendQuestUpdate(p, int(questID))
	w.sendTo(p, proto.MsgSServerMsg, buildServerMsg("Quest accepted: "+qd.Name))
	w.sendQuestIndicators(p)
}

// handleQuestAbandon gives a quest up; it can be taken again later.
func (w *World) handleQuestAbandon(p *Player, payload []byte) {
	id, err := proto.NewReader(payload).ReadU16()
	if err != nil || !p.hasActiveQuest(int(id)) {
		return
	}
	delete(p.ActiveQuests, int(id))
	delete(p.questMarks, int(id))
	if qd := questDefByID(int(id)); qd != nil {
		w.say(p, "You give up \""+qd.Name+"\".")
	}
	w.sendQuestIndicators(p)
}

func (w *World) handleQuestTurnin(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	questID, err := r.ReadU16()
	if err != nil {
		return
	}
	qd := questDefByID(int(questID))
	if qd == nil || !p.hasActiveQuest(qd.ID) {
		return
	}
	if !w.questCanTurnIn(p, qd) {
		w.sendTo(p, proto.MsgSServerMsg, buildServerMsg("Quest not yet complete."))
		return
	}

	// Remove required items from inventory for gather objectives.
	for _, obj := range qd.Objectives {
		if obj.Type == QuestObjGather {
			w.removeItemsFromInventoryByTypes(p, obj.ObjTypes, obj.Required)
		}
	}

	// Award rewards.
	p.Gold += qd.RewardGold
	for _, item := range qd.RewardItems {
		w.giveOrDrop(p, item.ObjIndex, item.Amount)
	}

	delete(p.ActiveQuests, qd.ID)
	delete(p.questMarks, qd.ID)
	if p.CompletedQuests == nil {
		p.CompletedQuests = make(map[int]bool)
	}
	p.CompletedQuests[qd.ID] = true

	wr := proto.NewWriter(16)
	wr.WriteU16(uint16(qd.ID))
	wr.WriteI32(int32(qd.RewardGold))
	wr.WriteI32(int32(qd.RewardXP))
	w.sendTo(p, proto.MsgSQuestComplete, wr.Bytes())
	w.sendTo(p, proto.MsgSInventory, p.BuildInventory())
	w.sendStats(p)
	if qd.CompletionMsg != "" {
		w.sendTo(p, proto.MsgSServerMsg, buildServerMsg(qd.CompletionMsg))
	}

	w.checkAchievements(p, "quests_completed", 1)
	w.giveXP(p, qd.RewardXP)
	w.sendQuestIndicators(p)
}

func (w *World) questCanTurnIn(p *Player, qd *QuestDef) bool {
	progress, ok := p.ActiveQuests[qd.ID]
	if !ok {
		return false
	}
	for i, obj := range qd.Objectives {
		var current int
		switch obj.Type {
		case QuestObjGather:
			current = w.countInInventoryByTypes(p, obj.ObjTypes)
		case QuestObjDeliver:
			current = obj.Required // deliver is always ready once accepted
		default:
			current = progress[i]
		}
		if current < obj.Required {
			return false
		}
	}
	return true
}

func (w *World) questProgressStr(p *Player, qd *QuestDef) string {
	progress, ok := p.ActiveQuests[qd.ID]
	if !ok {
		return ""
	}
	out := ""
	for i, obj := range qd.Objectives {
		var current int
		switch obj.Type {
		case QuestObjGather:
			current = w.countInInventoryByTypes(p, obj.ObjTypes)
		case QuestObjDeliver:
			if out != "" {
				out += ", "
			}
			out += obj.Label
			continue
		default:
			current = progress[i]
		}
		current = imin(current, obj.Required)
		if out != "" {
			out += ", "
		}
		out += fmt.Sprintf("%s: %d/%d", obj.Label, current, obj.Required)
	}
	return out
}

// sendQuestUpdate: u16 id, str progress, str name, str where, u8 ready to hand in,
// i16 x, i16 y of where to go next (0 = nowhere special), str description,
// i32 gold, i32 xp, u8 n × (i16 obj, u16 amount).
func (w *World) sendQuestUpdate(p *Player, questID int) {
	qd := questDefByID(questID)
	if qd == nil {
		return
	}
	ready := w.questCanTurnIn(p, qd)
	where := qd.Where
	if ready && qd.Objectives[0].Type != QuestObjDeliver {
		where = "Done! Return to the " + qd.TurninNameMatch + "."
	}
	mark := w.questMark(p, qd, ready)
	if p.questMarks == nil {
		p.questMarks = make(map[int][2]int)
	}
	p.questMarks[questID] = mark

	wr := proto.NewWriter(256)
	wr.WriteU16(uint16(questID))
	wr.WriteStr(w.questProgressStr(p, qd))
	wr.WriteStr(qd.Name)
	wr.WriteStr(where)
	wr.WriteU8(b2u(ready))
	wr.WriteI16(int16(mark[0]))
	wr.WriteI16(int16(mark[1]))
	wr.WriteStr(qd.Desc)
	wr.WriteI32(int32(qd.RewardGold))
	wr.WriteI32(int32(qd.RewardXP))
	wr.WriteU8(uint8(len(qd.RewardItems)))
	for _, item := range qd.RewardItems {
		wr.WriteI16(int16(item.ObjIndex))
		wr.WriteU16(uint16(item.Amount))
	}
	w.sendTo(p, proto.MsgSQuestUpdate, wr.Bytes())
}

// questMark is where to go next: whoever takes the quest in once it is done, or
// the nearest home of what has to be killed. {0, 0} if there is no one place.
func (w *World) questMark(p *Player, qd *QuestDef, ready bool) [2]int {
	nearest := func(ok func(*NPC) bool) [2]int {
		best, at := 1<<30, [2]int{}
		for _, npc := range w.npcs {
			if npc.SpawnMapID != p.MapID || npc.OwnerID != 0 || npc.IsEventNPC || !ok(npc) {
				continue
			}
			if d := dist(npc.SpawnX, npc.SpawnY, p.X, p.Y); d < best {
				best, at = d, [2]int{npc.SpawnX, npc.SpawnY}
			}
		}
		return at
	}
	if ready {
		return nearest(func(n *NPC) bool { return !n.Def.Hostile && containsInsensitive(n.Def.Name, qd.TurninNameMatch) })
	}
	for i, obj := range qd.Objectives {
		if p.ActiveQuests[qd.ID][i] >= obj.Required {
			continue
		}
		switch obj.Type {
		case QuestObjKill: // anything the player can manage
			return nearest(func(n *NPC) bool { return !n.peaceful() && !n.isGuard() && n.MaxHP <= 25+12*p.Level })
		case QuestObjKillSpecific:
			return nearest(func(n *NPC) bool { return !n.peaceful() && containsInsensitive(n.Def.Name, obj.ParamStr) })
		case QuestObjExplore:
			if m, x, y := w.gameData.Place(obj.Param, 50, 50); m == p.MapID {
				return [2]int{x, y}
			}
		}
	}
	return [2]int{}
}

const questMarkTicks = 20 // 5 s

// tickQuestMarks moves the marks on a player's map along with them.
func (w *World) tickQuestMarks(p *Player) {
	if p.questMarkWait--; p.questMarkWait > 0 || len(p.ActiveQuests) == 0 {
		return
	}
	p.questMarkWait = questMarkTicks
	for _, id := range p.activeQuestIDs() {
		if qd := questDefByID(id); qd != nil && w.questMark(p, qd, w.questCanTurnIn(p, qd)) != p.questMarks[id] {
			w.sendQuestUpdate(p, id)
		}
	}
}

// sendQuestLog tells a player who has just joined about the quests they are on.
func (w *World) sendQuestLog(p *Player) {
	for id := range p.ActiveQuests {
		w.sendQuestUpdate(p, id)
	}
}

func (w *World) sendQuestIndicators(p *Player) {
	type indicator struct {
		npcInstanceID int32
		symbol        string
	}
	var indicators []indicator

	for _, npc := range w.npcs {
		if npc.MapID != p.MapID || npc.Def.Hostile {
			continue
		}
		nameLower := strings.ToLower(npc.Def.Name)
		sym := ""
		for i := range questDefs {
			qd := &questDefs[i]
			giverMatch := strings.ToLower(qd.GiverNameMatch)
			turninMatch := strings.ToLower(qd.TurninNameMatch)
			isGiver := giverMatch != "" && strings.Contains(nameLower, giverMatch)
			isTurnin := turninMatch != "" && strings.Contains(nameLower, turninMatch)

			if isTurnin && p.hasActiveQuest(qd.ID) && w.questCanTurnIn(p, qd) {
				sym = "?"
				break
			}
			if isGiver && sym != "?" && !p.hasActiveQuest(qd.ID) && !p.hasCompletedQuest(qd.ID) && p.Level >= qd.LevelReq && p.hasAllPrereqsComplete(qd.Prereqs) {
				sym = "!"
			}
		}
		if sym != "" {
			indicators = append(indicators, indicator{npc.InstanceID, sym})
		}
	}

	wr := proto.NewWriter(64)
	wr.WriteU16(uint16(len(indicators)))
	for _, ind := range indicators {
		wr.WriteI32(ind.npcInstanceID)
		wr.WriteStr(ind.symbol)
	}
	w.sendTo(p, proto.MsgSQuestIndicators, wr.Bytes())
}

// countQuestStep adds one to every unfinished step that matches.
func (w *World) countQuestStep(p *Player, match func(QuestObjective) bool) {
	for _, id := range p.activeQuestIDs() {
		qd, progress := questDefByID(id), p.ActiveQuests[id]
		if qd == nil {
			continue
		}
		changed := false
		for i, obj := range qd.Objectives {
			if match(obj) && progress[i] < obj.Required {
				progress[i]++
				changed = true
			}
		}
		if !changed {
			continue
		}
		w.sendQuestUpdate(p, id)
		if w.questCanTurnIn(p, qd) {
			w.say(p, "["+qd.Name+"] Done! Return to the "+qd.TurninNameMatch+".")
			w.sendQuestIndicators(p)
		}
	}
}

func (w *World) onKillNPC(p *Player, npcName string) {
	w.countQuestStep(p, func(o QuestObjective) bool {
		return o.Type == QuestObjKill || (o.Type == QuestObjKillSpecific && o.ParamStr != "" && containsInsensitive(npcName, o.ParamStr))
	})
	w.checkAchievements(p, "kills_monsters", 1)
}

func (w *World) onCraftItem(p *Player, action string) {
	w.countQuestStep(p, func(o QuestObjective) bool {
		return o.Type == QuestObjCraft && strings.EqualFold(o.ParamStr, action)
	})
	w.checkAchievements(p, "items_crafted", 1)
}

func (w *World) onCookItem(p *Player) {
	w.countQuestStep(p, func(o QuestObjective) bool { return o.Type == QuestObjCook })
	w.checkAchievements(p, "items_crafted", 1)
}

// onExploreMap updates quest progress for explore objectives.
func (w *World) onExploreMap(p *Player, mapID int) {
	w.trackMapVisit(p, mapID)
	for questID, progress := range p.ActiveQuests {
		qd := questDefByID(questID)
		if qd == nil {
			continue
		}
		for i, obj := range qd.Objectives {
			if obj.Type == QuestObjExplore && obj.Param == mapID {
				if progress[i] < obj.Required {
					progress[i]++
					w.sendQuestUpdate(p, questID)
					if w.questCanTurnIn(p, qd) {
						w.sendTo(p, proto.MsgSServerMsg, buildServerMsg("["+qd.Name+"] Quest complete! Return to turn in."))
						w.sendQuestIndicators(p)
					}
				}
			}
		}
	}
}

// countInInventory counts items with objIndex in the player's inventory.
func (w *World) countInInventory(p *Player, objIndex int) int {
	count := 0
	for _, slot := range p.Inventory {
		if slot != nil && !slot.Equipped && slot.ObjIndex == objIndex {
			count += slot.Amount
		}
	}
	return count
}

// countInInventoryByTypes counts inventory items whose obj_type is in the given set.
func (w *World) countInInventoryByTypes(p *Player, objTypes []int) int {
	if len(objTypes) == 0 {
		return 0
	}
	typeSet := make(map[int]bool, len(objTypes))
	for _, t := range objTypes {
		typeSet[t] = true
	}
	count := 0
	for _, slot := range p.Inventory {
		if slot == nil || slot.Equipped {
			continue
		}
		obj := w.gameData.GetObject(slot.ObjIndex)
		if obj != nil && typeSet[obj.ObjType] {
			count += slot.Amount
		}
	}
	return count
}

// removeItemsFromInventoryByTypes removes `required` total items whose obj_type is in the set.
func (w *World) removeItemsFromInventoryByTypes(p *Player, objTypes []int, required int) {
	if len(objTypes) == 0 || required <= 0 {
		return
	}
	typeSet := make(map[int]bool, len(objTypes))
	for _, t := range objTypes {
		typeSet[t] = true
	}
	remaining := required
	for i, slot := range p.Inventory {
		if remaining <= 0 {
			break
		}
		if slot == nil || slot.Equipped {
			continue
		}
		obj := w.gameData.GetObject(slot.ObjIndex)
		if obj == nil || !typeSet[obj.ObjType] {
			continue
		}
		if slot.Amount <= remaining {
			remaining -= slot.Amount
			p.Inventory[i] = nil
		} else {
			slot.Amount -= remaining
			remaining = 0
		}
	}
}

// Player quest helpers.
func (p *Player) hasActiveQuest(questID int) bool {
	if p.ActiveQuests == nil {
		return false
	}
	_, ok := p.ActiveQuests[questID]
	return ok
}

func (p *Player) hasCompletedQuest(questID int) bool {
	if p.CompletedQuests == nil {
		return false
	}
	return p.CompletedQuests[questID]
}

func (p *Player) hasAllPrereqsComplete(prereqs []int) bool {
	for _, id := range prereqs {
		if !p.hasCompletedQuest(id) {
			return false
		}
	}
	return true
}

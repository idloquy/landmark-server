package main

import (
	"github.com/idloquy/landmark-server/pkg/api"
	"github.com/idloquy/landmark-server/cmd/http/database"
)

func apiRequestMarkToDatabaseMark(mark api.RequestMark) database.Mark {
	return database.Mark {
		ID: [16]byte{}, 
		Latitude: mark.Latitude,
		Longitude: mark.Longitude,
		Description: mark.Description,
	}
}

func apiMarkToDatabaseMark(mark api.Mark) database.Mark {
	return database.Mark {
		ID: mark.ID,
		Latitude: mark.Latitude,
		Longitude: mark.Longitude,
		Description: mark.Description,
	}
}

func databaseMarkToAPIMark(mark database.Mark) api.Mark {
	return api.Mark {
		ID: mark.ID,
		Latitude: mark.Latitude,
		Longitude: mark.Longitude,
		Description: mark.Description,
	}
}

func databaseMarkGroupToAPIMarkGroup(markGroup database.MarkGroup) api.MarkGroup {
	var marks []api.Mark
	for _, mark := range markGroup.Marks {
		marks = append(marks, databaseMarkToAPIMark(mark))
	}

	return api.MarkGroup {
		ID: markGroup.ID,
		Name: markGroup.Name,
		Marks: marks,
	}
}

func apiEditTokenToDatabaseEditToken(token api.EditToken) database.EditToken {
	return database.EditToken(token)
}

func databaseEditTokenToAPIEditToken(token database.EditToken) api.EditToken {
	return api.EditToken(token)
}

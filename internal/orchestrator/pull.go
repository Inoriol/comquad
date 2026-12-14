package orchestrator

import (
	"github.com/Inoriol/comquad/internal/logger"
	"github.com/Inoriol/comquad/internal/output"
)

// Pull pulls images defined in compose.yaml without starting containers.
// It follows the same transpile/reconcile pipeline as Up but only starts
// .image units. The diff and confirmation behave like Up unless NoDiff is set.
func (o *Orchestrator) Pull(pullOpts PullOptions) error {
	pullStrategy := pullOpts.PullStrategy
	if pullStrategy == "" {
		pullStrategy = "always"
	}

	prepared, err := o.prepareDeployment(pullStrategy, pullOpts.DryRun)
	if err != nil {
		return err
	}
	if prepared.dryRun {
		return nil
	}

	applied, err := o.applyDeployment(prepared, !pullOpts.NoDiff)
	if err != nil {
		return err
	}
	if applied == nil {
		return nil // user declined the update
	}
	projectFiles := applied.projectFiles

	if !output.IsJSONMode() {
		logger.Action("Pulling images...")
	}
	if err := o.handleImages(projectFiles, prepared.units, pullStrategy); err != nil {
		applied.rollback(o, prepared)
		return err
	}

	imagesPulled := imagesFromProjectFiles(projectFiles, prepared.prefix)

	if output.IsJSONMode() {
		return output.PrintJSON(&output.PullData{
			Project:      o.projectName,
			ImagesPulled: imagesPulled,
			Success:      true,
		})
	}

	logger.Success("Successfully pulled images for project: " + o.projectName)
	return nil
}

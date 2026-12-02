"""Stand-in for mflux's ModelConfig in the worker's tests."""


class ModelConfig:
    def __init__(self, model_name):
        self.model_name = model_name

    @staticmethod
    def from_name(model_name=None, base_model=None):
        names = {"dev": "black-forest-labs/FLUX.1-dev", "schnell": "black-forest-labs/FLUX.1-schnell",
                 "dev-kontext": "black-forest-labs/FLUX.1-Kontext-dev",
                 "qwen-image-edit": "Qwen/Qwen-Image-Edit-2509", "qwen-image-2.1": "Qwen/Qwen-Image-2.1"}
        if model_name not in names:
            raise ValueError("unknown model " + str(model_name))
        return ModelConfig(names[model_name])
